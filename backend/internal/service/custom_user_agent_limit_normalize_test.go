package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeUserAgentForLimit(t *testing.T) {
	t.Run("strips client, trailing build, and OS minor/patch versions while keeping OS major and arch", func(t *testing.T) {
		k1, l1 := NormalizeUserAgentForLimit("Codex Desktop/0.169.1 (Mac OS 26.3.1; arm64) unknown (Codex Desktop; 26.1111.71704)")
		k2, l2 := NormalizeUserAgentForLimit("Codex Desktop/0.171.0-alpha.13 (Mac OS 26.7.0; arm64) unknown (Codex Desktop; 26.1117.31558)")
		require.Equal(t, "Codex Desktop (Mac OS 26; arm64)", l1)
		require.Equal(t, "codex desktop (mac os 26; arm64)", k1)
		require.Equal(t, k1, k2)
		require.Equal(t, l1, l2)
	})

	t.Run("collapses screenshot Windows 11 build upgrades from 5 entries to 3", func(t *testing.T) {
		raws := []string{
			"Codex Desktop/0.178.0-alpha.5 (Windows 10.0.26300; x86_64) unknown (Codex Desktop; 26.1212.42035)",
			"cc-switch",
			"codex-tui/0.175.0 (Windows 10.0.26300; x86_64) WarpTerminal (codex-tui; 0.175.0)",
			"Codex Desktop/0.174.0-alpha.17 (Windows 10.0.26200; x86_64) unknown (Codex Desktop; 26.1201.41126)",
			"codex-tui/0.171.0 (Windows 10.0.26200; x86_64) WarpTerminal (codex-tui; 0.172.0)",
		}
		distinct := make(map[string]string)
		for _, raw := range raws {
			key, label := NormalizeUserAgentForLimit(raw)
			distinct[key] = label
		}
		require.Len(t, distinct, 3)
		require.Equal(t, "Codex Desktop (Windows 11; x86_64)", distinct["codex desktop (windows 11; x86_64)"])
		require.Equal(t, "codex-tui (Windows 11; x86_64)", distinct["codex-tui (windows 11; x86_64)"])
		require.Equal(t, "cc-switch", distinct["cc-switch"])
	})

	t.Run("separates different OS major versions, Windows 10 vs 11, truncated env, and bare UA", func(t *testing.T) {
		cases := []struct {
			name      string
			raw       string
			wantLabel string
		}{
			{
				name:      "macOS 26.3.1 full",
				raw:       "Codex Desktop/0.169.1 (Mac OS 26.3.1; arm64) unknown (Codex Desktop; 26.1111.71704)",
				wantLabel: "Codex Desktop (Mac OS 26; arm64)",
			},
			{
				name:      "macOS 26.7.0 merges into macOS 26",
				raw:       "Codex Desktop/0.176.0-alpha.10 (Mac OS 26.7.0; arm64) unknown (Codex Desktop; 26.1204.51411)",
				wantLabel: "Codex Desktop (Mac OS 26; arm64)",
			},
			{
				name:      "macOS 27.2.0 different OS major version",
				raw:       "Codex Desktop/0.171.0-alpha.13 (Mac OS 27.2.0; arm64) unknown (Codex Desktop; 26.1117.31558)",
				wantLabel: "Codex Desktop (Mac OS 27; arm64)",
			},
			{
				name:      "macOS 27.3.0 merges into macOS 27",
				raw:       "Codex Desktop/0.178.0-alpha.5 (Mac OS 27.3.0; arm64) unknown (Codex Desktop; 26.1212.32238)",
				wantLabel: "Codex Desktop (Mac OS 27; arm64)",
			},
			{
				name:      "macOS 15.5.0 stays distinct",
				raw:       "codex-tui/0.177.3 (Mac OS 15.5.0; arm64) xterm-256color (codex-tui; 0.177.3)",
				wantLabel: "codex-tui (Mac OS 15; arm64)",
			},
			{
				name:      "Windows 10 19045 stays Windows 10",
				raw:       "Codex Desktop/0.178.0-alpha.5 (Windows 10.0.19045; x86_64) unknown (Codex Desktop; 26.1212.21740)",
				wantLabel: "Codex Desktop (Windows 10; x86_64)",
			},
			{
				name:      "Windows 10 19044 merges into Windows 10",
				raw:       "Codex Desktop/0.174.0 (Windows 10.0.19044; x86_64) unknown",
				wantLabel: "Codex Desktop (Windows 10; x86_64)",
			},
			{
				name:      "Windows 11 threshold build 22000",
				raw:       "Codex Desktop/0.171.0 (Windows 10.0.22000; x86_64) unknown",
				wantLabel: "Codex Desktop (Windows 11; x86_64)",
			},
			{
				name:      "Windows 11 22631 merges into Windows 11",
				raw:       "Codex Desktop/0.178.0-alpha.5 (Windows 10.0.22631; x86_64) unknown (Codex Desktop; 26.1212.42035)",
				wantLabel: "Codex Desktop (Windows 11; x86_64)",
			},
			{
				name:      "Windows 11 26100 merges into Windows 11",
				raw:       "Codex Desktop/0.178.0-alpha.5 (Windows 10.0.26100; x86_64) unknown (Codex Desktop; 26.1212.32238)",
				wantLabel: "Codex Desktop (Windows 11; x86_64)",
			},
			{
				name:      "Windows 11 26320 merges into Windows 11",
				raw:       "Codex Desktop/0.178.0-alpha.5 (Windows 10.0.26320; x86_64) unknown (Codex Desktop; 26.1212.32238)",
				wantLabel: "Codex Desktop (Windows 11; x86_64)",
			},
			{
				name:      "Windows 11.0.26300 future version stays Windows 11",
				raw:       "Codex Desktop/0.180.0 (Windows 11.0.26300; x86_64)",
				wantLabel: "Codex Desktop (Windows 11; x86_64)",
			},
			{
				name:      "truncated unclosed parenthesis",
				raw:       "Codex Desktop/0.169.1 (Mac OS 26.3.1",
				wantLabel: "Codex Desktop (Mac OS 26)",
			},
			{
				name:      "bare client without env",
				raw:       "Codex Desktop/0.171.0-alpha.13",
				wantLabel: "Codex Desktop",
			},
			{
				name:      "codex tui ignores terminal and originator versions",
				raw:       "codex-tui/0.164.0 (Mac OS 27.0.1; arm64) ghostty/1.3.1 (codex-tui; 0.163.0)",
				wantLabel: "codex-tui (Mac OS 27; arm64)",
			},
			{
				name:      "codex tui different terminal same machine merges",
				raw:       "codex-tui/0.167.1 (Mac OS 27.2.1; arm64) iTerm.app/3.7.4 (codex-tui; 0.166.0)",
				wantLabel: "codex-tui (Mac OS 27; arm64)",
			},
			{
				name:      "intellij air upgrades collapse across Win11 builds",
				raw:       "IntelliJ Air/0.171.0 (Windows 10.0.26200; x86_64) unknown (codex-tui; 0.171.0)",
				wantLabel: "IntelliJ Air (Windows 11; x86_64)",
			},
			{
				name:      "Ubuntu 22.4.0 and 22.04.5 merge into Ubuntu 22",
				raw:       "Codex Desktop/0.177.4 (Ubuntu 22.4.0; x86_64) unknown (Codex Desktop; 26.1209.41427)",
				wantLabel: "Codex Desktop (Ubuntu 22; x86_64)",
			},
			{
				name:      "Ubuntu 22.04.5 LTS merges into Ubuntu 22",
				raw:       "Codex Desktop/0.179.0 (Ubuntu 22.04.5 LTS; x86_64)",
				wantLabel: "Codex Desktop (Ubuntu 22 LTS; x86_64)",
			},
			{
				name:      "Ubuntu 24.4.0 stays distinct from Ubuntu 22",
				raw:       "codex-tui/0.164.0 (Ubuntu 24.4.0; x86_64) vscode/1.147.0 (codex-tui; 0.171.0)",
				wantLabel: "codex-tui (Ubuntu 24; x86_64)",
			},
			{
				name:      "Debian minor upgrade merges into Debian 12",
				raw:       "codex_cli_rs/0.172.0 (Debian 12.8.1; x86_64) xterm-256color",
				wantLabel: "codex_cli_rs (Debian 12; x86_64)",
			},
			{
				name:      "Linux kernel minor/patch trims while keeping 64-bit",
				raw:       "App/1.0 (Linux 6.8.0-45-generic; 64-bit)",
				wantLabel: "App (Linux 6; 64-bit)",
			},
			{
				name:      "Browser Windows NT 10.0 keeps Win64 and x64",
				raw:       "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
				wantLabel: "Mozilla (Windows NT 10; Win64; x64)",
			},
			{
				name:      "Browser macOS underscore version trims to major",
				raw:       "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
				wantLabel: "Mozilla (Macintosh; Intel Mac OS X 10)",
			},
			{
				name:      "Slash-separated Darwin version in env trims to major",
				raw:       "curl/8.7.1 (Darwin/24.3.0; arm64)",
				wantLabel: "curl (Darwin/24; arm64)",
			},
			{
				name:      "URL inside env is preserved",
				raw:       "Bot/1.0 (+https://example.com/bot.html)",
				wantLabel: "Bot (+https://example.com/bot.html)",
			},
			{
				name:      "openai python sdk strips trailing space-separated version",
				raw:       "OpenAI/Python 3.51.0",
				wantLabel: "OpenAI/Python",
			},
			{
				name:      "claude cli strips version keeps external cli tag",
				raw:       "claude-cli/1.0.83 (external, cli)",
				wantLabel: "claude-cli (external, cli)",
			},
			{
				name:      "go http client strips version",
				raw:       "Go-http-client/2.0",
				wantLabel: "Go-http-client",
			},
			{
				name:      "empty user agent",
				raw:       "   \t\n ",
				wantLabel: "(empty)",
			},
		}

		seen := make(map[string]string)
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				key, label := NormalizeUserAgentForLimit(tc.raw)
				require.Equal(t, tc.wantLabel, label)
				seen[tc.name] = key

				// Normalization must remain idempotent when re-applied to a stored label.
				reKey, reLabel := NormalizeUserAgentForLimit(label)
				require.Equal(t, key, reKey)
				require.Equal(t, label, reLabel)
			})
		}

		require.Equal(t, seen["macOS 26.3.1 full"], seen["macOS 26.7.0 merges into macOS 26"])
		require.Equal(t, seen["macOS 27.2.0 different OS major version"], seen["macOS 27.3.0 merges into macOS 27"])
		require.Equal(t, seen["Windows 10 19045 stays Windows 10"], seen["Windows 10 19044 merges into Windows 10"])
		require.Equal(t, seen["Windows 11 threshold build 22000"], seen["Windows 11 22631 merges into Windows 11"])
		require.Equal(t, seen["Windows 11 threshold build 22000"], seen["Windows 11 26100 merges into Windows 11"])
		require.Equal(t, seen["Windows 11 threshold build 22000"], seen["Windows 11 26320 merges into Windows 11"])
		require.Equal(t, seen["Windows 11 threshold build 22000"], seen["Windows 11.0.26300 future version stays Windows 11"])
		require.NotEqual(t, seen["Windows 10 19045 stays Windows 10"], seen["Windows 11 threshold build 22000"])
		require.Equal(t, seen["codex tui ignores terminal and originator versions"], seen["codex tui different terminal same machine merges"])
		require.NotEqual(t, seen["macOS 26.3.1 full"], seen["macOS 27.2.0 different OS major version"])
		require.NotEqual(t, seen["truncated unclosed parenthesis"], seen["bare client without env"])
		require.NotEqual(t, seen["truncated unclosed parenthesis"], seen["macOS 26.3.1 full"])
	})

	t.Run("normalizes whitespace and case-folds key", func(t *testing.T) {
		k1, _ := NormalizeUserAgentForLimit("  codex-tui/0.164.0   (Mac OS  27.0.1;arm64)  ")
		k2, _ := NormalizeUserAgentForLimit("Codex-TUI/0.165.0 (Mac OS 27.3.0; arm64)")
		require.Equal(t, k1, k2)
	})
}
