-- Fork-owned hourly Codex reset detection backed by codex-reset.com/api/forecast.
-- This feature is independent from the per-account official reset linkage. It
-- refreshes OpenAI accounts after a new global reset time is observed and, only
-- when the reset is verified, clears daily/weekly/monthly subscription usage.

ALTER TABLE custom_codex_reset_actions DROP CONSTRAINT IF EXISTS custom_codex_reset_actions_source_check;
ALTER TABLE custom_codex_reset_actions
    ADD CONSTRAINT custom_codex_reset_actions_source_check
    CHECK (source IN ('manual','official','scheduled','forecast'));
ALTER TABLE custom_codex_reset_actions
    ADD COLUMN IF NOT EXISTS monthly_before NUMERIC(20,10),
    ADD COLUMN IF NOT EXISTS monthly_after NUMERIC(20,10);

CREATE TABLE IF NOT EXISTS custom_codex_forecast_reset_state (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    last_reset_at TIMESTAMPTZ,
    last_checked_at TIMESTAMPTZ,
    next_check_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    last_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO custom_codex_forecast_reset_state(id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS custom_codex_forecast_reset_events (
    reset_at TIMESTAMPTZ PRIMARY KEY,
    forecast_updated_at TIMESTAMPTZ,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status TEXT NOT NULL DEFAULT 'processing' CHECK (status IN ('processing','completed','superseded')),
    completed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS custom_codex_forecast_reset_events_status_idx
    ON custom_codex_forecast_reset_events(status, reset_at DESC);

CREATE TABLE IF NOT EXISTS custom_codex_forecast_reset_accounts (
    reset_at TIMESTAMPTZ NOT NULL REFERENCES custom_codex_forecast_reset_events(reset_at) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','succeeded','skipped')),
    reason TEXT NOT NULL DEFAULT '',
    reset_count INTEGER NOT NULL DEFAULT 0,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_attempt_at TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (reset_at, account_id)
);
CREATE INDEX IF NOT EXISTS custom_codex_forecast_reset_accounts_due_idx
    ON custom_codex_forecast_reset_accounts(reset_at, account_id)
    WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS custom_codex_forecast_quota_history (
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    observed_at TIMESTAMPTZ NOT NULL,
    snapshot JSONB NOT NULL,
    PRIMARY KEY (account_id, observed_at)
);
CREATE INDEX IF NOT EXISTS custom_codex_forecast_quota_history_time_idx
    ON custom_codex_forecast_quota_history(observed_at);
