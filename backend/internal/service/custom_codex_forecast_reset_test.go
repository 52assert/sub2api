package service

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCustomCodexForecastParseResponse(t *testing.T) {
	now := time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC)
	resetAt, updatedAt, raw, err := parseCustomCodexForecastResponse(strings.NewReader(`{"updated_at":"2026-12-20T04:54:49.267Z","last_reset_at":"2026-12-19T21:56:02.000Z"}`), now)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 19, 21, 56, 2, 0, time.UTC), resetAt)
	require.Equal(t, time.Date(2026, 12, 20, 4, 54, 49, 267_000_000, time.UTC), updatedAt)
	require.Contains(t, string(raw), "last_reset_at")

	for _, body := range []string{
		`not-json`,
		`{"updated_at":"2026-12-20T04:54:49.267Z"}`,
		`{"last_reset_at":null}`,
		`{"last_reset_at":"not-a-time"}`,
		`{"last_reset_at":"2026-12-20T05:06:00Z"}`,
		`{"last_reset_at":"2026-12-19T21:56:02.000Z"} ` + strings.Repeat(" ", customCodexForecastResetMaxResponseSize),
	} {
		_, _, _, err = parseCustomCodexForecastResponse(strings.NewReader(body), now)
		require.Error(t, err, body)
	}
}

func TestCustomCodexForecastResetEvidence(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	event := now.Add(-10 * time.Minute)
	identity := customResetIdentity(&Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "stable"}})
	high, low, three := 80.0, 0.5, 3.0
	before := customQuotaSnapshot{
		Identity: identity, At: event.Add(-time.Hour), Weekly: &high, WeeklyMinutes: 10080,
		WeeklyReset: event.Add(time.Hour),
	}
	after := customQuotaSnapshot{
		Identity: identity, At: now, Weekly: &low, WeeklyMinutes: 10080,
		WeeklyReset: event.Add(7 * 24 * time.Hour),
	}
	confirmed, reason := customCodexForecastResetEvidence(before, after, event, now)
	require.True(t, confirmed)
	require.Empty(t, reason)

	// A fresh weekly cycle near the reset is enough even when the account was
	// idle or already consumed a few percent after the reset.
	after.Weekly = &three
	after.WeeklyReset = event.Add(7 * 24 * time.Hour)
	confirmed, reason = customCodexForecastResetEvidence(customQuotaSnapshot{}, after, event, now)
	require.True(t, confirmed)
	require.Empty(t, reason)

	// A natural cycle that started well before the global reset is not evidence.
	oldCycle := after
	oldCycle.WeeklyReset = event.Add(-24*time.Hour + 7*24*time.Hour)
	confirmed, reason = customCodexForecastResetEvidence(customQuotaSnapshot{}, oldCycle, event, now)
	require.False(t, confirmed)
	require.Equal(t, "missing_baseline", reason)

	// Identity changes and missing weekly windows fail closed.
	wrongIdentity := after
	wrongIdentity.Identity = "different"
	confirmed, reason = customCodexForecastResetEvidence(before, wrongIdentity, event, now)
	require.False(t, confirmed)
	require.Equal(t, "account_identity_changed", reason)
	noWeekly := after
	noWeekly.Weekly = nil
	confirmed, reason = customCodexForecastResetEvidence(before, noWeekly, event, now)
	require.False(t, confirmed)
	require.Equal(t, "missing_weekly_window", reason)
	stale := after
	stale.At = now.Add(-10 * time.Minute)
	confirmed, reason = customCodexForecastResetEvidence(before, stale, event, now)
	require.False(t, confirmed)
	require.Equal(t, "stale_snapshot", reason)
}
