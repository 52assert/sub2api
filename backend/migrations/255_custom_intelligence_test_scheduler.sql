-- Extend intelligence_tests for dual-probe verdicts, random jitter scheduling,
-- per-account 72h retention, and subscriber group-name isolation.

ALTER TABLE intelligence_tests
    ADD COLUMN IF NOT EXISTS probe_type VARCHAR(24) NOT NULL DEFAULT 'pelican'
        CHECK (probe_type IN ('dingdong', 'pelican', 'custom')),
    ADD COLUMN IF NOT EXISTS trigger_source VARCHAR(16) NOT NULL DEFAULT 'manual'
        CHECK (trigger_source IN ('manual', 'auto')),
    ADD COLUMN IF NOT EXISTS verdict VARCHAR(16) NOT NULL DEFAULT 'unknown'
        CHECK (verdict IN ('pass', 'fail', 'unknown')),
    ADD COLUMN IF NOT EXISTS auto_verdict VARCHAR(16) NOT NULL DEFAULT 'unknown'
        CHECK (auto_verdict IN ('pass', 'fail', 'unknown')),
    ADD COLUMN IF NOT EXISTS verdict_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS manual_override BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS scheduled_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS output_preview VARCHAR(240) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS svg_node_count INT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_intelligence_tests_account_created
    ON intelligence_tests(account_id, created_at DESC, id DESC);

-- Idempotent backfill for existing historical rows.
UPDATE intelligence_tests
SET probe_type = 'dingdong'
WHERE probe_type = 'pelican' AND prompt LIKE '%叮咚鸡%';

UPDATE intelligence_tests
SET verdict = 'fail', auto_verdict = 'fail'
WHERE status = 'failed' AND verdict = 'unknown';

UPDATE intelligence_tests
SET verdict = 'pass', auto_verdict = 'pass'
WHERE status = 'succeeded' AND verdict = 'unknown'
  AND probe_type = 'dingdong'
  AND (output LIKE '%大狗叫%' OR output LIKE '%大狗大狗叫%');

UPDATE intelligence_tests
SET verdict = 'fail', auto_verdict = 'fail'
WHERE status = 'succeeded' AND verdict = 'unknown'
  AND probe_type = 'dingdong';

-- Global auto-schedule configuration (singleton row id = 1, disabled by default).
CREATE TABLE IF NOT EXISTS custom_intelligence_test_settings (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    interval_minutes INT NOT NULL DEFAULT 30 CHECK (interval_minutes IN (30, 60, 120)),
    jitter_minutes INT NOT NULL DEFAULT 5 CHECK (jitter_minutes IN (0, 5, 10, 15)),
    model VARCHAR(200) NOT NULL DEFAULT 'gpt-6.3-astra',
    reasoning_effort VARCHAR(32) NOT NULL DEFAULT 'xhigh',
    dingdong_prompt TEXT NOT NULL DEFAULT '叮咚鸡',
    dingdong_keywords JSONB NOT NULL DEFAULT '["大狗叫","大狗大狗叫","大狗大狗叫叫","大狗大狗叫叫叫"]'::jsonb,
    pelican_cadence VARCHAR(16) NOT NULL DEFAULT 'manual' CHECK (pelican_cadence IN ('6h', '12h', 'manual')),
    pelican_prompt TEXT NOT NULL DEFAULT '生成 html，内容是 svg 绘制鹈鹕骑自行车 2D 动画，不用进行测试',
    account_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO custom_intelligence_test_settings(id) VALUES (1) ON CONFLICT DO NOTHING;

-- Per-account scheduling state with randomized next_run_at.
CREATE TABLE IF NOT EXISTS custom_intelligence_test_schedule_state (
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    probe_type VARCHAR(24) NOT NULL CHECK (probe_type IN ('dingdong', 'pelican')),
    next_scheduled_at TIMESTAMPTZ NOT NULL,
    next_run_at TIMESTAMPTZ NOT NULL,
    last_run_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, probe_type)
);

CREATE INDEX IF NOT EXISTS idx_custom_intelligence_schedule_due
    ON custom_intelligence_test_schedule_state(next_run_at);
