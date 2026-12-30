package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCustomIntelligenceTestSchedulerMigration(t *testing.T) {
	content, err := FS.ReadFile("255_custom_intelligence_test_scheduler.sql")
	require.NoError(t, err)

	sql := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS probe_type VARCHAR(24) NOT NULL DEFAULT 'pelican'")
	require.Contains(t, sql, "CHECK (probe_type IN ('dingdong', 'pelican', 'custom'))")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS trigger_source VARCHAR(16) NOT NULL DEFAULT 'manual'")
	require.Contains(t, sql, "CHECK (trigger_source IN ('manual', 'auto'))")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS verdict VARCHAR(16) NOT NULL DEFAULT 'unknown'")
	require.Contains(t, sql, "CHECK (verdict IN ('pass', 'fail', 'unknown'))")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS auto_verdict VARCHAR(16) NOT NULL DEFAULT 'unknown'")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS verdict_reason TEXT NOT NULL DEFAULT ''")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS manual_override BOOLEAN NOT NULL DEFAULT FALSE")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS scheduled_at TIMESTAMPTZ")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS output_preview VARCHAR(240) NOT NULL DEFAULT ''")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS svg_node_count INT NOT NULL DEFAULT 0")
	require.Contains(t, sql, "idx_intelligence_tests_account_created")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS custom_intelligence_test_settings")
	require.Contains(t, sql, "enabled BOOLEAN NOT NULL DEFAULT FALSE")
	require.Contains(t, sql, "interval_minutes INT NOT NULL DEFAULT 30 CHECK (interval_minutes IN (30, 60, 120))")
	require.Contains(t, sql, "jitter_minutes INT NOT NULL DEFAULT 5 CHECK (jitter_minutes IN (0, 5, 10, 15))")
	require.Contains(t, sql, "pelican_cadence VARCHAR(16) NOT NULL DEFAULT 'manual' CHECK (pelican_cadence IN ('6h', '12h', 'manual'))")
	require.Contains(t, sql, "INSERT INTO custom_intelligence_test_settings(id) VALUES (1) ON CONFLICT DO NOTHING;")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS custom_intelligence_test_schedule_state")
	require.Contains(t, sql, "idx_custom_intelligence_schedule_due")
}
