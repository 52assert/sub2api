package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCustomCodexForecastAutoResetMigration(t *testing.T) {
	content, err := FS.ReadFile("254_custom_codex_forecast_auto_reset.sql")
	require.NoError(t, err)

	sql := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, sql, "CHECK (source IN ('manual','official','scheduled','forecast'))")
	require.Contains(t, sql, "monthly_before NUMERIC(20,10)")
	require.Contains(t, sql, "monthly_after NUMERIC(20,10)")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS custom_codex_forecast_reset_state")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS custom_codex_forecast_reset_events")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS custom_codex_forecast_reset_accounts")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS custom_codex_forecast_quota_history")
}
