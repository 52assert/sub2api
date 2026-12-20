import { apiClient } from '../client'

export interface CodexAutoResetSummary {
  event_reset_at?: string | null
  baseline?: boolean
  accounts_total: number
  accounts_confirmed: number
  accounts_skipped: number
  accounts_pending: number
  subscriptions_reset: number
}

export interface CodexAutoResetState {
  enabled: boolean
  last_reset_at: string | null
  last_checked_at: string | null
  next_check_at: string | null
  last_error: string
  last_summary?: CodexAutoResetSummary | null
}

export async function getCodexAutoResetSettings(): Promise<CodexAutoResetState> {
  const { data } = await apiClient.get<CodexAutoResetState>('/admin/settings/codex-auto-reset')
  return data
}

export async function updateCodexAutoResetSettings(enabled: boolean): Promise<CodexAutoResetState> {
  const { data } = await apiClient.put<CodexAutoResetState>('/admin/settings/codex-auto-reset', { enabled })
  return data
}

export async function runCodexAutoResetNow(): Promise<CodexAutoResetState> {
  const { data } = await apiClient.post<CodexAutoResetState>('/admin/settings/codex-auto-reset/run')
  return data
}
