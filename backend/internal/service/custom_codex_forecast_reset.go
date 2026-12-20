package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const (
	customCodexForecastResetURL             = "https://codex-reset.com/api/forecast"
	customCodexForecastResetInterval        = time.Hour
	customCodexForecastResetEventMaxAge     = 24 * time.Hour
	customCodexForecastResetMaxAttempts     = 24
	customCodexForecastResetBatchSize       = 20
	customCodexForecastResetProbeTimeout    = 30 * time.Second
	customCodexForecastResetRequestTimeout  = 20 * time.Second
	customCodexForecastResetMaxResponseSize = 256 * 1024
)

// CustomCodexForecastResetSummary is the latest event summary shown in settings.
type CustomCodexForecastResetSummary struct {
	EventResetAt       *time.Time `json:"event_reset_at,omitempty"`
	Baseline           bool       `json:"baseline,omitempty"`
	AccountsTotal      int        `json:"accounts_total"`
	AccountsConfirmed  int        `json:"accounts_confirmed"`
	AccountsSkipped    int        `json:"accounts_skipped"`
	AccountsPending    int        `json:"accounts_pending"`
	SubscriptionsReset int        `json:"subscriptions_reset"`
}

// CustomCodexForecastResetState is the persisted global automation state.
type CustomCodexForecastResetState struct {
	Enabled       bool                             `json:"enabled"`
	LastResetAt   *time.Time                       `json:"last_reset_at"`
	LastCheckedAt *time.Time                       `json:"last_checked_at"`
	NextCheckAt   *time.Time                       `json:"next_check_at"`
	LastError     string                           `json:"last_error"`
	LastSummary   *CustomCodexForecastResetSummary `json:"last_summary,omitempty"`
}

// CustomCodexForecastResetService polls codex-reset.com hourly, refreshes the
// linked OpenAI accounts to verify a reset, then clears daily/weekly/monthly
// subscription usage for verified accounts. State and per-event deduplication
// live in PostgreSQL so restarts and multiple instances never reset twice.
type CustomCodexForecastResetService struct {
	db            *sql.DB
	accounts      AccountRepository
	subscriptions *SubscriptionService
	refresh       func(context.Context, *Account) (map[string]any, error)
	client        *http.Client
	now           func() time.Time
	interval      time.Duration

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	wake   chan struct{}
}

func NewCustomCodexForecastResetService(db *sql.DB, accounts AccountRepository, subscriptions *SubscriptionService) *CustomCodexForecastResetService {
	ctx, cancel := context.WithCancel(context.Background())
	return &CustomCodexForecastResetService{
		db:            db,
		accounts:      accounts,
		subscriptions: subscriptions,
		client: &http.Client{
			Timeout: customCodexForecastResetRequestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now:      time.Now,
		interval: customCodexForecastResetInterval,
		ctx:      ctx,
		cancel:   cancel,
		wake:     make(chan struct{}, 1),
	}
}

func (s *CustomCodexForecastResetService) Start() {
	if s == nil || s.db == nil {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		select {
		case <-s.ctx.Done():
			return
		case <-timer.C:
		}
		s.runWork(s.ctx)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				s.runWork(s.ctx)
			case <-s.wake:
				s.runWork(s.ctx)
			}
		}
	}()
}

func (s *CustomCodexForecastResetService) runWork(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	defer cancel()
	if err := s.work(ctx); err != nil && parent.Err() == nil {
		slog.Warn("custom_codex_forecast_reset_failed", "error", err)
	}
}

func (s *CustomCodexForecastResetService) Stop() {
	if s == nil {
		return
	}
	s.cancel()
	s.wg.Wait()
}

func (s *CustomCodexForecastResetService) nowTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *CustomCodexForecastResetService) pollInterval() time.Duration {
	if s.interval > 0 {
		return s.interval
	}
	return customCodexForecastResetInterval
}

func (s *CustomCodexForecastResetService) triggerWake() {
	if s == nil || s.wake == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func parseCustomCodexForecastResponse(reader io.Reader, now time.Time) (time.Time, time.Time, []byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, customCodexForecastResetMaxResponseSize+1))
	if err != nil {
		return time.Time{}, time.Time{}, nil, err
	}
	if len(data) > customCodexForecastResetMaxResponseSize {
		return time.Time{}, time.Time{}, nil, errors.New("forecast response too large")
	}
	var payload struct {
		UpdatedAt   string `json:"updated_at"`
		LastResetAt string `json:"last_reset_at"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return time.Time{}, time.Time{}, nil, errors.New("invalid forecast JSON")
	}
	rawResetAt := strings.TrimSpace(payload.LastResetAt)
	if rawResetAt == "" {
		return time.Time{}, time.Time{}, nil, errors.New("forecast last_reset_at is missing")
	}
	resetAt, err := time.Parse(time.RFC3339Nano, rawResetAt)
	if err != nil {
		return time.Time{}, time.Time{}, nil, errors.New("invalid forecast last_reset_at")
	}
	if resetAt.After(now.Add(5 * time.Minute)) {
		return time.Time{}, time.Time{}, nil, errors.New("forecast last_reset_at is in the future")
	}
	var updatedAt time.Time
	if strings.TrimSpace(payload.UpdatedAt) != "" {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(payload.UpdatedAt)); parseErr == nil {
			updatedAt = parsed
		}
	}
	return resetAt.UTC(), updatedAt.UTC(), data, nil
}

func (s *CustomCodexForecastResetService) claimPoll(ctx context.Context) (bool, error) {
	seconds := int(s.pollInterval().Seconds())
	if seconds <= 0 {
		seconds = int(customCodexForecastResetInterval.Seconds())
	}
	var id int
	err := s.db.QueryRowContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET next_check_at=NOW()+($1 * INTERVAL '1 second'), updated_at=NOW()
 WHERE id=1 AND enabled AND (next_check_at IS NULL OR next_check_at<=NOW())
 RETURNING id`, seconds).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *CustomCodexForecastResetService) forecastEnabled(ctx context.Context) (bool, error) {
	var enabled bool
	err := s.db.QueryRowContext(ctx, `SELECT enabled FROM custom_codex_forecast_reset_state WHERE id=1`).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return enabled, err
}

func (s *CustomCodexForecastResetService) recordPollError(ctx context.Context, cause error) {
	// Local bookkeeping must survive a canceled worker context.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	reason := safeCustomForecastReason(cause)
	_, _ = s.db.ExecContext(writeCtx, `UPDATE custom_codex_forecast_reset_state
 SET last_checked_at=NOW(), last_error=$1, updated_at=NOW() WHERE id=1`, reason)
}

func safeCustomForecastReason(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request_timeout"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "last_reset_at"), strings.Contains(msg, "invalid forecast"), strings.Contains(msg, "too large"):
		return "invalid_forecast"
	case strings.Contains(msg, "status"), strings.Contains(msg, "request failed"), strings.Contains(msg, "timeout"):
		return "forecast_unavailable"
	default:
		return "forecast_unavailable"
	}
}

func (s *CustomCodexForecastResetService) work(ctx context.Context) error {
	claimed, err := s.claimPoll(ctx)
	if err != nil {
		return err
	}
	if claimed {
		if err = s.pollForecast(ctx); err != nil {
			s.recordPollError(ctx, err)
			return err
		}
		if err = s.recordForecastSnapshots(ctx); err != nil {
			slog.Warn("custom_codex_forecast_snapshot_failed", "error", err)
		}
	} else {
		enabled, stateErr := s.forecastEnabled(ctx)
		if stateErr != nil {
			return stateErr
		}
		if !enabled {
			return nil
		}
	}
	return s.processPendingAccounts(ctx)
}

func (s *CustomCodexForecastResetService) pollForecast(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, customCodexForecastResetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sub2api-codex-auto-reset/1")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("forecast request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("forecast HTTP status %d", resp.StatusCode)
	}
	resetAt, updatedAt, raw, err := parseCustomCodexForecastResponse(resp.Body, s.nowTime())
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var persistedLastReset sql.NullTime
	if err = tx.QueryRowContext(ctx, `SELECT last_reset_at FROM custom_codex_forecast_reset_state WHERE id=1 FOR UPDATE`).Scan(&persistedLastReset); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET last_checked_at=NOW(), last_error='', updated_at=NOW() WHERE id=1`); err != nil {
		return err
	}

	shouldRegister := false
	baselineOnly := false
	switch {
	case !persistedLastReset.Valid:
		// On first activation, process a recent reset (within 24h) once. Older
		// history becomes the baseline so enabling never replays stale resets.
		if !resetAt.Before(s.nowTime().Add(-customCodexForecastResetEventMaxAge)) {
			shouldRegister = true
		} else {
			baselineOnly = true
		}
	case resetAt.After(persistedLastReset.Time):
		shouldRegister = true
	}
	if shouldRegister {
		if err = s.registerForecastEvent(ctx, tx, resetAt, updatedAt, raw); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET last_reset_at=$1, updated_at=NOW() WHERE id=1`, resetAt); err != nil {
			return err
		}
	} else if baselineOnly {
		summary, _ := json.Marshal(CustomCodexForecastResetSummary{EventResetAt: &resetAt, Baseline: true})
		if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET last_reset_at=$1, last_summary=$2, updated_at=NOW() WHERE id=1`, resetAt, string(summary)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *CustomCodexForecastResetService) registerForecastEvent(ctx context.Context, tx *sql.Tx, resetAt, updatedAt time.Time, raw []byte) error {
	payload := string(raw)
	if !json.Valid(raw) {
		payload = "{}"
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO custom_codex_forecast_reset_events(reset_at,forecast_updated_at,payload)
 VALUES($1,$2,$3) ON CONFLICT (reset_at) DO NOTHING`, resetAt, nullTimeValue(updatedAt), payload)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		return nil
	}
	// A newer reset supersedes an older unresolved event.
	if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_accounts a
 SET status='skipped', reason='superseded', next_attempt_at=NULL, completed_at=NOW()
 FROM custom_codex_forecast_reset_events e
 WHERE a.reset_at=e.reset_at AND e.status='processing' AND e.reset_at<$1 AND a.status='pending'`, resetAt); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_events
 SET status='superseded', completed_at=NOW() WHERE status='processing' AND reset_at<$1`, resetAt); err != nil {
		return err
	}
	ids, err := customCodexForecastTargetAccountIDs(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = tx.ExecContext(ctx, `INSERT INTO custom_codex_forecast_reset_accounts(reset_at,account_id,status,next_attempt_at)
 VALUES($1,$2,'pending',NOW()) ON CONFLICT DO NOTHING`, resetAt, id); err != nil {
			return err
		}
	}
	return nil
}

func nullTimeValue(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func customCodexForecastTargetAccountIDs(ctx context.Context, q customResetQuery) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT a.id
 FROM accounts a
 JOIN account_groups ag ON ag.account_id=a.id
 JOIN groups g ON g.id=ag.group_id
 JOIN user_subscriptions us ON us.group_id=g.id
 WHERE a.platform='openai' AND a.type='oauth' AND a.deleted_at IS NULL AND a.status='active'
 AND g.deleted_at IS NULL AND g.subscription_type='subscription'
 AND us.deleted_at IS NULL AND us.status='active' AND us.starts_at<=NOW() AND us.expires_at>NOW()
 ORDER BY a.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *CustomCodexForecastResetService) recordForecastSnapshots(ctx context.Context) error {
	ids, err := customCodexForecastTargetAccountIDs(ctx, s.db)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		a, loadErr := s.accounts.GetByID(ctx, id)
		if loadErr != nil || !isCustomCodexForecastResetAccount(a) {
			continue
		}
		snapshot := customAccountSnapshot(a)
		if snapshot.At.IsZero() || snapshot.Identity == "" {
			continue
		}
		raw, marshalErr := json.Marshal(snapshot)
		if marshalErr != nil {
			continue
		}
		if _, err = s.db.ExecContext(ctx, `INSERT INTO custom_codex_forecast_quota_history(account_id,observed_at,snapshot)
 VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, id, snapshot.At, string(raw)); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM custom_codex_forecast_quota_history WHERE observed_at<NOW()-INTERVAL '2 days'`)
	return err
}

func isCustomCodexForecastResetAccount(a *Account) bool {
	if a == nil || a.Platform != PlatformOpenAI || a.Type != AccountTypeOAuth {
		return false
	}
	if a.IsShadow() || a.IsCredentialShadow() || a.IsSyntheticUITest() {
		return false
	}
	return a.Status == "active" && customResetIdentity(a) != ""
}

func (s *CustomCodexForecastResetService) processPendingAccounts(ctx context.Context) error {
	var resetAt time.Time
	err := s.db.QueryRowContext(ctx, `SELECT reset_at FROM custom_codex_forecast_reset_events
 WHERE status='processing' ORDER BY reset_at DESC LIMIT 1`).Scan(&resetAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	for processed := 0; processed < customCodexForecastResetBatchSize; processed++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		accountID, attempts, claimed, claimErr := s.claimForecastAccount(ctx, resetAt)
		if claimErr != nil {
			return claimErr
		}
		if !claimed {
			break
		}
		outcome := s.processForecastAccount(ctx, resetAt, accountID, attempts)
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		updateErr := s.finishForecastAccount(finishCtx, resetAt, accountID, outcome)
		cancel()
		if updateErr != nil {
			return updateErr
		}
	}
	return s.refreshForecastEventState(ctx, resetAt)
}

func (s *CustomCodexForecastResetService) claimForecastAccount(ctx context.Context, resetAt time.Time) (int64, int, bool, error) {
	seconds := int(s.pollInterval().Seconds())
	if seconds <= 0 {
		seconds = int(customCodexForecastResetInterval.Seconds())
	}
	var accountID int64
	var attempts int
	err := s.db.QueryRowContext(ctx, `WITH next AS (
 SELECT reset_at,account_id FROM custom_codex_forecast_reset_accounts
 WHERE reset_at=$1 AND status='pending' AND (next_attempt_at IS NULL OR next_attempt_at<=NOW())
 ORDER BY account_id LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE custom_codex_forecast_reset_accounts a
 SET attempts=a.attempts+1,last_attempt_at=NOW(),next_attempt_at=NOW()+($2 * INTERVAL '1 second')
 FROM next WHERE a.reset_at=next.reset_at AND a.account_id=next.account_id
 RETURNING a.account_id,a.attempts`, resetAt, seconds).Scan(&accountID, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return accountID, attempts, true, nil
}

type customCodexForecastAccountOutcome struct {
	status     string
	reason     string
	resetCount int
}

func (s *CustomCodexForecastResetService) processForecastAccount(ctx context.Context, resetAt time.Time, accountID int64, attempts int) customCodexForecastAccountOutcome {
	now := s.nowTime()
	if attempts > customCodexForecastResetMaxAttempts || now.Sub(resetAt) > customCodexForecastResetEventMaxAge {
		return customCodexForecastAccountOutcome{status: "skipped", reason: "verification_window_expired"}
	}
	a, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return customCodexForecastAccountOutcome{status: "skipped", reason: "account_not_found"}
	}
	if !isCustomCodexForecastResetAccount(a) {
		return customCodexForecastAccountOutcome{status: "skipped", reason: "unsupported_account"}
	}
	hasSubs, err := s.accountHasForecastSubscriptions(ctx, accountID)
	if err != nil {
		return customCodexForecastAccountOutcome{status: "pending", reason: "subscription_check_failed"}
	}
	if !hasSubs {
		return customCodexForecastAccountOutcome{status: "skipped", reason: "no_active_subscriptions"}
	}
	before := s.forecastBaselineSnapshot(ctx, accountID, resetAt, a)
	if s.refresh == nil {
		return customCodexForecastAccountOutcome{status: "pending", reason: "refresh_unavailable"}
	}
	probeCtx, cancel := context.WithTimeout(ctx, customCodexForecastResetProbeTimeout)
	updates, probeErr := s.refresh(probeCtx, a)
	cancel()
	if probeErr != nil || len(updates) == 0 || !hasOpenAIQuotaObservation(updates) {
		return customCodexForecastAccountOutcome{status: "pending", reason: "refresh_failed"}
	}
	mergeAccountExtra(a, updates)
	after := customAccountSnapshot(a)
	confirmed, reason := customCodexForecastResetEvidence(before, after, resetAt, s.nowTime())
	if !confirmed {
		switch reason {
		case "account_identity_changed", "missing_identity":
			return customCodexForecastAccountOutcome{status: "skipped", reason: reason}
		default:
			return customCodexForecastAccountOutcome{status: "pending", reason: reason}
		}
	}
	count, err := s.applyForecastSubscriptionReset(ctx, accountID, customResetIdentity(a), resetAt, s.nowTime())
	if err != nil {
		slog.Warn("custom_codex_forecast_apply_failed", "account_id", accountID, "reset_at", resetAt, "error", err)
		return customCodexForecastAccountOutcome{status: "pending", reason: "apply_failed"}
	}
	return customCodexForecastAccountOutcome{status: "succeeded", reason: "", resetCount: count}
}

func (s *CustomCodexForecastResetService) forecastBaselineSnapshot(ctx context.Context, accountID int64, resetAt time.Time, a *Account) customQuotaSnapshot {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT snapshot FROM custom_codex_forecast_quota_history
 WHERE account_id=$1 AND observed_at<=$2 ORDER BY observed_at DESC LIMIT 1`, accountID, resetAt).Scan(&raw)
	if err == nil {
		var snapshot customQuotaSnapshot
		if json.Unmarshal(raw, &snapshot) == nil && !snapshot.At.IsZero() {
			return snapshot
		}
	}
	current := customAccountSnapshot(a)
	if !current.At.IsZero() && current.At.Before(resetAt) {
		return current
	}
	return customQuotaSnapshot{}
}

func customCodexForecastResetEvidence(before, after customQuotaSnapshot, event, now time.Time) (bool, string) {
	if after.Identity == "" {
		return false, "missing_identity"
	}
	if before.Identity != "" && before.Identity != after.Identity {
		return false, "account_identity_changed"
	}
	if !after.At.After(event) || after.At.Before(now.Add(-5*time.Minute)) || after.At.After(now.Add(time.Minute)) {
		return false, "stale_snapshot"
	}
	if after.Weekly == nil || after.WeeklyMinutes != 10080 {
		return false, "missing_weekly_window"
	}
	if *after.Weekly < 0 || *after.Weekly > 100 {
		return false, "usage_not_near_zero"
	}
	if evidence := customResetEvidence(before, after, event, now); evidence == "confirmed" {
		return true, ""
	}
	cycleStart, ok := customResetCycleStart(after)
	if ok && !cycleStart.Before(event.Add(-2*time.Hour)) {
		if !before.WeeklyReset.IsZero() && after.WeeklyReset.After(before.WeeklyReset.Add(time.Hour)) && *after.Weekly <= 50 {
			return true, ""
		}
		if *after.Weekly <= 10 {
			return true, ""
		}
		if (before.At.IsZero() || before.Weekly == nil || before.WeeklyMinutes != 10080) && *after.Weekly <= 50 {
			return true, ""
		}
	}
	if before.Identity == "" {
		return false, "missing_baseline"
	}
	if evidence := customResetEvidence(before, after, event, now); evidence != "" && evidence != "confirmed" {
		return false, evidence
	}
	return false, "not_reset_yet"
}

func (s *CustomCodexForecastResetService) accountHasForecastSubscriptions(ctx context.Context, accountID int64) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM user_subscriptions us JOIN groups g ON g.id=us.group_id
 WHERE us.deleted_at IS NULL AND g.deleted_at IS NULL AND us.status='active'
 AND us.starts_at<=NOW() AND us.expires_at>NOW() AND g.subscription_type='subscription'
 AND EXISTS(SELECT 1 FROM account_groups ag WHERE ag.account_id=$1 AND ag.group_id=us.group_id)
)`, accountID).Scan(&exists)
	return exists, err
}

func (s *CustomCodexForecastResetService) applyForecastSubscriptionReset(ctx context.Context, accountID int64, expectedIdentity string, resetAt, now time.Time) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var upstreamAccountID string
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(credentials->>'chatgpt_account_id','')
 FROM accounts WHERE id=$1 AND deleted_at IS NULL AND platform='openai' AND type='oauth' FOR UPDATE`, accountID).Scan(&upstreamAccountID); err != nil {
		return 0, err
	}
	identity := customResetIdentity(&Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": upstreamAccountID}})
	if expectedIdentity == "" || identity == "" || identity != expectedIdentity {
		return 0, infraerrors.Conflict("CODEX_FORECAST_IDENTITY_CHANGED", "Upstream account identity changed; reset skipped")
	}
	rows, err := tx.QueryContext(ctx, `SELECT us.id,us.user_id,us.group_id,us.daily_usage_usd,us.weekly_usage_usd,us.monthly_usage_usd
 FROM user_subscriptions us JOIN groups g ON g.id=us.group_id
 WHERE us.deleted_at IS NULL AND g.deleted_at IS NULL AND us.status='active'
 AND us.starts_at<=NOW() AND us.expires_at>NOW() AND g.subscription_type='subscription'
 AND EXISTS(SELECT 1 FROM account_groups ag WHERE ag.account_id=$1 AND ag.group_id=us.group_id)
 ORDER BY us.id FOR UPDATE OF us`, accountID)
	if err != nil {
		return 0, err
	}
	type forecastSubscription struct {
		id, userID, groupID    int64
		daily, weekly, monthly float64
	}
	subs := []forecastSubscription{}
	for rows.Next() {
		var sub forecastSubscription
		if err = rows.Scan(&sub.id, &sub.userID, &sub.groupID, &sub.daily, &sub.weekly, &sub.monthly); err != nil {
			_ = rows.Close()
			return 0, err
		}
		subs = append(subs, sub)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return 0, err
	}
	operationID := "forecast:" + resetAt.UTC().Format(time.RFC3339Nano)
	dayStart := timezone.StartOfDay(now)
	changed := []forecastSubscription{}
	for _, sub := range subs {
		var officialRecent bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM custom_codex_reset_actions
 WHERE subscription_id=$1 AND source='official' AND created_at>=$2
)`, sub.id, resetAt.Add(-2*time.Hour)).Scan(&officialRecent); err != nil {
			return 0, err
		}
		dailyAfter, weeklyAfter, monthlyAfter := 0.0, 0.0, 0.0
		if officialRecent {
			dailyAfter = sub.daily
			weeklyAfter = sub.weekly
		}
		var claimed int64
		err = tx.QueryRowContext(ctx, `INSERT INTO custom_codex_reset_actions
 (operation_id,subscription_id,account_id,source,actor_id,daily_before,weekly_before,daily_after,weekly_after,monthly_before,monthly_after)
 VALUES($1,$2,$3,'forecast',NULL,$4,$5,$6,$7,$8,$9)
 ON CONFLICT DO NOTHING RETURNING subscription_id`,
			operationID, sub.id, accountID, sub.daily, sub.weekly, dailyAfter, weeklyAfter, sub.monthly, monthlyAfter).Scan(&claimed)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if officialRecent {
			_, err = tx.ExecContext(ctx, `UPDATE user_subscriptions
 SET monthly_usage_usd=0, monthly_window_start=$2, updated_at=NOW() WHERE id=$1`, sub.id, now)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE user_subscriptions
 SET daily_usage_usd=0,weekly_usage_usd=0,monthly_usage_usd=0,
 daily_window_start=$2,weekly_window_start=$3,monthly_window_start=$3,updated_at=NOW()
 WHERE id=$1`, sub.id, dayStart, now)
		}
		if err != nil {
			return 0, err
		}
		changed = append(changed, sub)
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	if s.subscriptions != nil {
		for _, sub := range changed {
			if cacheErr := s.subscriptions.invalidateSubscriptionCaches(sub.userID, sub.groupID); cacheErr != nil {
				slog.Warn("custom_codex_forecast_cache_refresh_failed", "account_id", accountID, "subscription_id", sub.id, "error", cacheErr)
			}
		}
	}
	return len(changed), nil
}

func (s *CustomCodexForecastResetService) finishForecastAccount(ctx context.Context, resetAt time.Time, accountID int64, outcome customCodexForecastAccountOutcome) error {
	if outcome.status == "pending" && (outcome.reason == "" || outcome.reason == "verification_window_expired") {
		outcome.status = "skipped"
	}
	if outcome.status == "pending" {
		var attempts int
		if err := s.db.QueryRowContext(ctx, `SELECT attempts FROM custom_codex_forecast_reset_accounts WHERE reset_at=$1 AND account_id=$2`, resetAt, accountID).Scan(&attempts); err != nil {
			return err
		}
		if attempts >= customCodexForecastResetMaxAttempts || s.nowTime().Sub(resetAt) > customCodexForecastResetEventMaxAge {
			outcome.status = "skipped"
			outcome.reason = "verification_window_expired"
		}
	}
	_, err := s.db.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_accounts
 SET status=$3,reason=$4,reset_count=$5,
 completed_at=CASE WHEN $3='pending' THEN NULL ELSE NOW() END
 WHERE reset_at=$1 AND account_id=$2`, resetAt, accountID, outcome.status, outcome.reason, outcome.resetCount)
	return err
}

func (s *CustomCodexForecastResetService) refreshForecastEventState(ctx context.Context, resetAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var summary CustomCodexForecastResetSummary
	summary.EventResetAt = &resetAt
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*),
 COALESCE(SUM(CASE WHEN status='succeeded' THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN status='skipped' THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END),0),
 COALESCE(SUM(reset_count),0)
 FROM custom_codex_forecast_reset_accounts WHERE reset_at=$1`, resetAt).
		Scan(&summary.AccountsTotal, &summary.AccountsConfirmed, &summary.AccountsSkipped, &summary.AccountsPending, &summary.SubscriptionsReset); err != nil {
		return err
	}
	if summary.AccountsPending == 0 {
		if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_events
 SET status=CASE WHEN status='processing' THEN 'completed' ELSE status END,
 completed_at=CASE WHEN status='processing' THEN COALESCE(completed_at,NOW()) ELSE completed_at END
 WHERE reset_at=$1`, resetAt); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET last_summary=$1, updated_at=NOW() WHERE id=1`, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

func scanCustomCodexForecastResetState(row interface{ Scan(...any) error }) (*CustomCodexForecastResetState, error) {
	state := &CustomCodexForecastResetState{}
	var lastReset, lastChecked, nextCheck sql.NullTime
	var summaryRaw []byte
	if err := row.Scan(&state.Enabled, &lastReset, &lastChecked, &nextCheck, &state.LastError, &summaryRaw); err != nil {
		return nil, err
	}
	if lastReset.Valid {
		t := lastReset.Time
		state.LastResetAt = &t
	}
	if lastChecked.Valid {
		t := lastChecked.Time
		state.LastCheckedAt = &t
	}
	if nextCheck.Valid {
		t := nextCheck.Time
		state.NextCheckAt = &t
	}
	if len(summaryRaw) > 0 {
		var summary CustomCodexForecastResetSummary
		if json.Unmarshal(summaryRaw, &summary) == nil {
			state.LastSummary = &summary
		}
	}
	return state, nil
}

func (s *CustomCodexForecastResetService) GetState(ctx context.Context) (*CustomCodexForecastResetState, error) {
	if s == nil || s.db == nil {
		return &CustomCodexForecastResetState{}, nil
	}
	state, err := scanCustomCodexForecastResetState(s.db.QueryRowContext(ctx, `SELECT
 enabled,last_reset_at,last_checked_at,next_check_at,last_error,last_summary
 FROM custom_codex_forecast_reset_state WHERE id=1`))
	if errors.Is(err, sql.ErrNoRows) {
		return &CustomCodexForecastResetState{}, nil
	}
	return state, err
}

func (s *CustomCodexForecastResetService) SetEnabled(ctx context.Context, enabled bool) (*CustomCodexForecastResetState, error) {
	if s == nil || s.db == nil {
		return nil, infraerrors.ServiceUnavailable("CODEX_FORECAST_RESET_UNAVAILABLE", "Codex auto reset service is unavailable")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET enabled=$1,
 next_check_at=CASE WHEN $1 THEN CASE WHEN enabled THEN COALESCE(next_check_at,NOW()) ELSE NOW() END ELSE NULL END,
 last_error=CASE WHEN $1 THEN last_error ELSE '' END,
 updated_at=NOW() WHERE id=1`, enabled); err != nil {
		return nil, err
	}
	if enabled {
		s.triggerWake()
	}
	return s.GetState(ctx)
}

func (s *CustomCodexForecastResetService) TriggerNow(ctx context.Context) (*CustomCodexForecastResetState, error) {
	if s == nil || s.db == nil {
		return nil, infraerrors.ServiceUnavailable("CODEX_FORECAST_RESET_UNAVAILABLE", "Codex auto reset service is unavailable")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE custom_codex_forecast_reset_state
 SET next_check_at=NOW(), updated_at=NOW() WHERE id=1 AND enabled`)
	if err != nil {
		return nil, err
	}
	if n, rowsErr := result.RowsAffected(); rowsErr != nil {
		return nil, rowsErr
	} else if n == 0 {
		return nil, infraerrors.BadRequest("CODEX_FORECAST_RESET_DISABLED", "Enable Codex auto reset before running a check")
	}
	s.triggerWake()
	return s.GetState(ctx)
}
