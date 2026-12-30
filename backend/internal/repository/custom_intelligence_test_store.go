package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

const intelligenceScheduleLockID int64 = 2

func (r *intelligenceTestRepository) GetSettings(ctx context.Context) (service.IntelligenceTestScheduleSettings, error) {
	defaults := service.DefaultIntelligenceTestScheduleSettings()
	var (
		out         service.IntelligenceTestScheduleSettings
		keywordsRaw []byte
		accountsRaw []byte
		updatedAt   sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, `SELECT
enabled, interval_minutes, jitter_minutes, model, reasoning_effort,
dingdong_prompt, dingdong_keywords, pelican_cadence, pelican_prompt, account_ids, updated_at
FROM custom_intelligence_test_settings
WHERE id = 1`).Scan(
		&out.Enabled,
		&out.IntervalMinutes,
		&out.JitterMinutes,
		&out.Model,
		&out.ReasoningEffort,
		&out.DingdongPrompt,
		&keywordsRaw,
		&out.PelicanCadence,
		&out.PelicanPrompt,
		&accountsRaw,
		&updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	if len(keywordsRaw) > 0 {
		_ = json.Unmarshal(keywordsRaw, &out.DingdongKeywords)
	}
	if len(out.DingdongKeywords) == 0 {
		out.DingdongKeywords = service.DefaultDingdongKeywordsSlice()
	}
	if len(accountsRaw) > 0 {
		_ = json.Unmarshal(accountsRaw, &out.AccountIDs)
	}
	if out.AccountIDs == nil {
		out.AccountIDs = []int64{}
	}
	if updatedAt.Valid {
		t := updatedAt.Time
		out.UpdatedAt = &t
	}
	return out, nil
}

func (r *intelligenceTestRepository) SaveSettings(ctx context.Context, settings service.IntelligenceTestScheduleSettings) (service.IntelligenceTestScheduleSettings, error) {
	keywordsRaw, err := json.Marshal(settings.DingdongKeywords)
	if err != nil {
		return settings, err
	}
	accountIDs := settings.AccountIDs
	if accountIDs == nil {
		accountIDs = []int64{}
	}
	accountsRaw, err := json.Marshal(accountIDs)
	if err != nil {
		return settings, err
	}
	var updatedAt time.Time
	err = r.db.QueryRowContext(ctx, `INSERT INTO custom_intelligence_test_settings (
id, enabled, interval_minutes, jitter_minutes, model, reasoning_effort,
dingdong_prompt, dingdong_keywords, pelican_cadence, pelican_prompt, account_ids, updated_at
) VALUES (1, $1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10::jsonb, NOW())
ON CONFLICT (id) DO UPDATE SET
enabled = EXCLUDED.enabled,
interval_minutes = EXCLUDED.interval_minutes,
jitter_minutes = EXCLUDED.jitter_minutes,
model = EXCLUDED.model,
reasoning_effort = EXCLUDED.reasoning_effort,
dingdong_prompt = EXCLUDED.dingdong_prompt,
dingdong_keywords = EXCLUDED.dingdong_keywords,
pelican_cadence = EXCLUDED.pelican_cadence,
pelican_prompt = EXCLUDED.pelican_prompt,
account_ids = EXCLUDED.account_ids,
updated_at = NOW()
RETURNING updated_at`,
		settings.Enabled,
		settings.IntervalMinutes,
		settings.JitterMinutes,
		settings.Model,
		settings.ReasoningEffort,
		settings.DingdongPrompt,
		string(keywordsRaw),
		settings.PelicanCadence,
		settings.PelicanPrompt,
		string(accountsRaw),
	).Scan(&updatedAt)
	if err != nil {
		return settings, err
	}
	settings.AccountIDs = accountIDs
	settings.UpdatedAt = &updatedAt
	return settings, nil
}

func (r *intelligenceTestRepository) UpdateVerdict(ctx context.Context, id int64, verdict string) (*service.IntelligenceTest, error) {
	item, err := scanIntelligenceTest(r.db.QueryRowContext(ctx, `UPDATE intelligence_tests
SET verdict = $2, manual_override = TRUE
WHERE id = $1
RETURNING `+intelligenceTestColumns, id, verdict).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrIntelligenceTestNotFound
	}
	return item, err
}

func (r *intelligenceTestRepository) ListScheduleStates(ctx context.Context) ([]service.IntelligenceTestScheduleState, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT account_id, probe_type, next_scheduled_at, next_run_at, last_run_at
FROM custom_intelligence_test_schedule_state`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var states []service.IntelligenceTestScheduleState
	for rows.Next() {
		var st service.IntelligenceTestScheduleState
		var lastRun sql.NullTime
		if scanErr := rows.Scan(&st.AccountID, &st.ProbeType, &st.NextScheduledAt, &st.NextRunAt, &lastRun); scanErr != nil {
			return nil, scanErr
		}
		if lastRun.Valid {
			t := lastRun.Time
			st.LastRunAt = &t
		}
		states = append(states, st)
	}
	return states, rows.Err()
}

func (r *intelligenceTestRepository) UpsertScheduleState(ctx context.Context, st service.IntelligenceTestScheduleState) error {
	var lastRun any
	if st.LastRunAt != nil {
		lastRun = st.LastRunAt.UTC()
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO custom_intelligence_test_schedule_state (
account_id, probe_type, next_scheduled_at, next_run_at, last_run_at, updated_at
) VALUES ($1, $2, $3, $4, $5, NOW())
ON CONFLICT (account_id, probe_type) DO UPDATE SET
next_scheduled_at = EXCLUDED.next_scheduled_at,
next_run_at = EXCLUDED.next_run_at,
last_run_at = COALESCE(EXCLUDED.last_run_at, custom_intelligence_test_schedule_state.last_run_at),
updated_at = NOW()`,
		st.AccountID, st.ProbeType, st.NextScheduledAt.UTC(), st.NextRunAt.UTC(), lastRun)
	return err
}

func (r *intelligenceTestRepository) DeleteScheduleStatesNotIn(ctx context.Context, activeAccountIDs []int64, includePelican bool) error {
	if len(activeAccountIDs) == 0 {
		_, err := r.db.ExecContext(ctx, `DELETE FROM custom_intelligence_test_schedule_state`)
		return err
	}
	if !includePelican {
		if _, err := r.db.ExecContext(ctx, `DELETE FROM custom_intelligence_test_schedule_state WHERE probe_type = 'pelican'`); err != nil {
			return err
		}
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM custom_intelligence_test_schedule_state WHERE NOT (account_id = ANY($1))`, pq.Array(activeAccountIDs))
	return err
}

func (r *intelligenceTestRepository) HasActiveJob(ctx context.Context, accountID int64, probeType string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (
SELECT 1 FROM intelligence_tests
WHERE account_id = $1 AND probe_type = $2 AND status IN ('queued', 'running')
)`, accountID, probeType).Scan(&exists)
	return exists, err
}

func (r *intelligenceTestRepository) WithScheduleLock(ctx context.Context, fn func(context.Context) error) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	var locked bool
	if err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1, $2)`, int64(244), intelligenceScheduleLockID).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock($1, $2)`, int64(244), intelligenceScheduleLockID)
	}()
	return fn(ctx)
}

func (r *intelligenceTestRepository) ListAdminTargets(ctx context.Context, since time.Time) ([]service.IntelligenceTestAdminTargetRow, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT
a.id, a.name, a.platform, a.type, a.status, a.schedulable, (a.proxy_id IS NOT NULL), st.next_run_at
FROM accounts a
LEFT JOIN custom_intelligence_test_schedule_state st
  ON st.account_id = a.id AND st.probe_type = 'dingdong'
WHERE a.deleted_at IS NULL
  AND (
    (a.platform = 'openai' AND a.type IN ('oauth', 'apikey'))
    OR EXISTS (
      SELECT 1 FROM intelligence_tests t
      WHERE t.account_id = a.id AND (t.status IN ('queued', 'running') OR t.created_at >= $1)
    )
  )
ORDER BY a.id ASC`, since.UTC())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make([]service.IntelligenceTestAdminTargetRow, 0)
	indexByID := make(map[int64]int)
	accountIDs := make([]int64, 0)
	for rows.Next() {
		var row service.IntelligenceTestAdminTargetRow
		var nextRun sql.NullTime
		if scanErr := rows.Scan(&row.AccountID, &row.AccountName, &row.Platform, &row.AccountType, &row.Status, &row.Schedulable, &row.HasProxy, &nextRun); scanErr != nil {
			return nil, scanErr
		}
		if nextRun.Valid {
			t := nextRun.Time
			row.NextRunAt = &t
		}
		indexByID[row.AccountID] = len(result)
		accountIDs = append(accountIDs, row.AccountID)
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(accountIDs) == 0 {
		return result, nil
	}

	groupRows, err := r.db.QueryContext(ctx, `SELECT ag.account_id, g.name
FROM account_groups ag
JOIN groups g ON g.id = ag.group_id AND g.deleted_at IS NULL
WHERE ag.account_id = ANY($1)
ORDER BY ag.account_id ASC, g.id ASC`, pq.Array(accountIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = groupRows.Close() }()
	for groupRows.Next() {
		var accID int64
		var groupName string
		if scanErr := groupRows.Scan(&accID, &groupName); scanErr != nil {
			return nil, scanErr
		}
		if idx, ok := indexByID[accID]; ok {
			result[idx].GroupNames = append(result[idx].GroupNames, groupName)
		}
	}
	return result, groupRows.Err()
}

func (r *intelligenceTestRepository) ListSubscriberTargets(ctx context.Context, userID int64, acceptLang string) ([]service.IntelligenceTestSubscriberTargetRow, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT
g.id, g.name, COALESCE(g.i18n, '{}'::jsonb), ag.account_id, a.platform, a.status, a.schedulable, st.next_run_at
FROM user_subscriptions us
JOIN groups g ON g.id = us.group_id AND g.deleted_at IS NULL
JOIN account_groups ag ON ag.group_id = g.id
JOIN accounts a ON a.id = ag.account_id AND a.deleted_at IS NULL
LEFT JOIN custom_intelligence_test_schedule_state st
  ON st.account_id = a.id AND st.probe_type = 'dingdong'
WHERE us.user_id = $1
  AND us.deleted_at IS NULL
  AND us.status = 'active'
  AND us.expires_at > NOW()
  AND (g.subscription_type IS NULL OR g.subscription_type = '' OR g.subscription_type = 'subscription')
ORDER BY g.id ASC, ag.priority ASC, ag.account_id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make([]service.IntelligenceTestSubscriberTargetRow, 0)
	for rows.Next() {
		var (
			row     service.IntelligenceTestSubscriberTargetRow
			i18nRaw []byte
			nextRun sql.NullTime
		)
		if scanErr := rows.Scan(&row.GroupID, &row.GroupName, &i18nRaw, &row.AccountID, &row.Platform, &row.Status, &row.Schedulable, &nextRun); scanErr != nil {
			return nil, scanErr
		}
		if len(i18nRaw) > 0 {
			var gi18n domain.GroupI18n
			if jsonErr := json.Unmarshal(i18nRaw, &gi18n); jsonErr == nil {
				row.GroupName = gi18n.LocalizeName(acceptLang, row.GroupName)
			}
		}
		if nextRun.Valid {
			t := nextRun.Time
			row.NextRunAt = &t
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
