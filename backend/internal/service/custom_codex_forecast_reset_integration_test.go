//go:build integration

package service

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

type customForecastTestAccounts struct {
	AccountRepository
	account *Account
}

func (r *customForecastTestAccounts) GetByID(_ context.Context, id int64) (*Account, error) {
	if r.account == nil || r.account.ID != id {
		return nil, ErrAccountNotFound
	}
	return r.account, nil
}

type customForecastTransport func(*http.Request) (*http.Response, error)

func (f customForecastTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCustomCodexForecastAutoResetTransactions(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("CUSTOM_RESET_TEST_DSN")
	if dsn == "" {
		container, err := postgres.Run(ctx, "postgres:17-alpine", postgres.WithDatabase("forecast_reset_test"), postgres.WithUsername("postgres"), postgres.WithPassword("forecast-reset-test-only"), postgres.BasicWaitStrategies())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, container.Terminate(context.Background())) })
		dsn, err = container.ConnectionString(ctx, "sslmode=disable")
		require.NoError(t, err)
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("custom_forecast_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, e := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE")
		require.NoError(t, e)
	})
	_, err = admin.Exec("CREATE TABLE " + pq.QuoteIdentifier(schema) + ".placeholder(id INT)")
	require.NoError(t, err)
	scopedDSN := strings.Replace(dsn, "?", "?search_path="+schema+"&", 1)
	if !strings.Contains(dsn, "?") {
		scopedDSN = dsn + "?search_path=" + schema
	}
	db, err := sql.Open("postgres", scopedDSN)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE accounts(id BIGINT PRIMARY KEY,platform TEXT,type TEXT,status TEXT,credentials JSONB NOT NULL DEFAULT '{}',deleted_at TIMESTAMPTZ);
 CREATE TABLE groups(id BIGINT PRIMARY KEY,name TEXT,subscription_type TEXT NOT NULL DEFAULT 'standard',deleted_at TIMESTAMPTZ);
 CREATE TABLE account_groups(account_id BIGINT REFERENCES accounts(id),group_id BIGINT REFERENCES groups(id),PRIMARY KEY(account_id,group_id));
 CREATE TABLE user_subscriptions(id BIGINT PRIMARY KEY,user_id BIGINT,group_id BIGINT,status TEXT,starts_at TIMESTAMPTZ,expires_at TIMESTAMPTZ,deleted_at TIMESTAMPTZ,daily_usage_usd NUMERIC(20,10),weekly_usage_usd NUMERIC(20,10),monthly_usage_usd NUMERIC(20,10),daily_window_start TIMESTAMPTZ,weekly_window_start TIMESTAMPTZ,monthly_window_start TIMESTAMPTZ,updated_at TIMESTAMPTZ);`)
	require.NoError(t, err)
	for _, name := range []string{"241_custom_codex_subscription_reset.sql", "242_custom_codex_reset_history.sql", "248_custom_account_action_schedules.sql", "254_custom_codex_forecast_auto_reset.sql"} {
		migration, readErr := migrations.FS.ReadFile(name)
		require.NoError(t, readErr)
		_, err = db.Exec(string(migration))
		require.NoError(t, err, name)
	}
	now := time.Now().Truncate(time.Second)
	eventAt := now.Add(-10 * time.Minute)
	updates := map[string]any{
		"codex_usage_updated_at":  now.Format(time.RFC3339),
		"codex_7d_used_percent":   3.0,
		"codex_7d_window_minutes": 10080,
		"codex_7d_reset_at":       eventAt.Add(7 * 24 * time.Hour).Format(time.RFC3339),
	}
	account := &Account{
		ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: "active",
		Credentials: map[string]any{"chatgpt_account_id": "stable-forecast-id"},
		Extra: map[string]any{
			"codex_usage_updated_at":  eventAt.Add(-time.Hour).Format(time.RFC3339),
			"codex_7d_used_percent":   80.0,
			"codex_7d_window_minutes": 10080,
			"codex_7d_reset_at":       eventAt.Add(time.Hour).Format(time.RFC3339),
		},
	}
	repo := &customForecastTestAccounts{account: account}
	_, err = db.Exec(`INSERT INTO accounts(id,platform,type,status,credentials) VALUES(1,'openai','oauth','active','{"chatgpt_account_id":"stable-forecast-id"}');
INSERT INTO groups(id,name,subscription_type) VALUES(1,'subscription group','subscription'),(2,'standard group','standard');
INSERT INTO account_groups VALUES(1,1),(1,2);
INSERT INTO user_subscriptions(id,user_id,group_id,status,starts_at,expires_at,daily_usage_usd,weekly_usage_usd,monthly_usage_usd,daily_window_start,weekly_window_start,monthly_window_start)
VALUES(1,11,1,'active',NOW()-INTERVAL '1 day',NOW()+INTERVAL '2 days',10,40,90,date_trunc('day',NOW()),NOW()-INTERVAL '1 day',NOW()-INTERVAL '10 days'),
(2,12,2,'active',NOW()-INTERVAL '1 day',NOW()+INTERVAL '2 days',10,40,90,date_trunc('day',NOW()),NOW()-INTERVAL '1 day',NOW()-INTERVAL '10 days'),
(3,13,1,'active',NOW()-INTERVAL '1 day',NOW()-INTERVAL '1 second',10,40,90,NOW(),NOW(),NOW()),
(4,14,1,'revoked',NOW()-INTERVAL '1 day',NOW()+INTERVAL '2 days',10,40,90,NOW(),NOW(),NOW()),
(5,15,1,'active',NOW()+INTERVAL '1 day',NOW()+INTERVAL '2 days',10,40,90,NOW(),NOW(),NOW());`)
	require.NoError(t, err)

	svc := NewCustomCodexForecastResetService(db, repo, nil)
	defer svc.Stop()
	svc.now = func() time.Time { return now }
	svc.client = &http.Client{Transport: customForecastTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, customCodexForecastResetURL, r.URL.String())
		body := fmt.Sprintf(`{"updated_at":%q,"last_reset_at":%q}`, now.Format(time.RFC3339), eventAt.Format(time.RFC3339))
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	refreshCalls := 0
	svc.refresh = func(_ context.Context, a *Account) (map[string]any, error) {
		refreshCalls++
		require.Equal(t, int64(1), a.ID)
		result := make(map[string]any, len(updates))
		for k, v := range updates {
			result[k] = v
		}
		return result, nil
	}
	_, err = db.Exec(`UPDATE custom_codex_forecast_reset_state SET enabled=TRUE,next_check_at=NOW()-INTERVAL '1 minute' WHERE id=1`)
	require.NoError(t, err)

	require.NoError(t, svc.work(ctx))
	require.Equal(t, 1, refreshCalls)
	var d, w, m float64
	var ds, ws, ms sql.NullTime
	require.NoError(t, db.QueryRow(`SELECT daily_usage_usd,weekly_usage_usd,monthly_usage_usd,daily_window_start,weekly_window_start,monthly_window_start FROM user_subscriptions WHERE id=1`).Scan(&d, &w, &m, &ds, &ws, &ms))
	require.Zero(t, d)
	require.Zero(t, w)
	require.Zero(t, m)
	require.True(t, ds.Valid && ws.Valid && ms.Valid)
	for _, id := range []int64{2, 3, 4, 5} {
		require.NoError(t, db.QueryRow(`SELECT daily_usage_usd,weekly_usage_usd,monthly_usage_usd FROM user_subscriptions WHERE id=$1`, id).Scan(&d, &w, &m))
		require.Equal(t, 10.0, d)
		require.Equal(t, 40.0, w)
		require.Equal(t, 90.0, m)
	}
	var actionCount int
	var monthlyBefore, monthlyAfter float64
	var source string
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM custom_codex_reset_actions WHERE source='forecast'`).Scan(&actionCount))
	require.Equal(t, 1, actionCount)
	require.NoError(t, db.QueryRow(`SELECT source,monthly_before,monthly_after FROM custom_codex_reset_actions WHERE subscription_id=1`).Scan(&source, &monthlyBefore, &monthlyAfter))
	require.Equal(t, "forecast", source)
	require.Equal(t, 90.0, monthlyBefore)
	require.Zero(t, monthlyAfter)
	var status string
	var resetCount int
	require.NoError(t, db.QueryRow(`SELECT status,reset_count FROM custom_codex_forecast_reset_accounts WHERE account_id=1`).Scan(&status, &resetCount))
	require.Equal(t, "succeeded", status)
	require.Equal(t, 1, resetCount)
	require.NoError(t, db.QueryRow(`SELECT status FROM custom_codex_forecast_reset_events WHERE reset_at=$1`, eventAt).Scan(&status))
	require.Equal(t, "completed", status)

	// Same last_reset_at on the next hourly check must not reset again.
	_, err = db.Exec(`UPDATE user_subscriptions SET daily_usage_usd=5,weekly_usage_usd=6,monthly_usage_usd=7 WHERE id=1`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE custom_codex_forecast_reset_state SET next_check_at=NOW()-INTERVAL '1 minute' WHERE id=1`)
	require.NoError(t, err)
	require.NoError(t, svc.work(ctx))
	require.Equal(t, 1, refreshCalls)
	require.NoError(t, db.QueryRow(`SELECT daily_usage_usd,weekly_usage_usd,monthly_usage_usd FROM user_subscriptions WHERE id=1`).Scan(&d, &w, &m))
	require.Equal(t, 5.0, d)
	require.Equal(t, 6.0, w)
	require.Equal(t, 7.0, m)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM custom_codex_reset_actions WHERE source='forecast'`).Scan(&actionCount))
	require.Equal(t, 1, actionCount)

	state, err := svc.GetState(ctx)
	require.NoError(t, err)
	require.True(t, state.Enabled)
	require.NotNil(t, state.LastResetAt)
	require.WithinDuration(t, eventAt, *state.LastResetAt, time.Second)
	require.NotNil(t, state.LastSummary)
	require.Equal(t, 1, state.LastSummary.AccountsConfirmed)
	require.Equal(t, 1, state.LastSummary.SubscriptionsReset)
}
