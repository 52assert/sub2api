import { apiClient } from './client'

export type IntelligenceTestStatus = 'queued' | 'running' | 'succeeded' | 'failed'
export type IntelligenceTestEffort = 'default' | 'none' | 'minimal' | 'low' | 'medium' | 'high' | 'xhigh' | 'max'
export type IntelligenceTestRunner = 'http' | 'codex_cli'
export type IntelligenceTestProbeType = 'dingdong' | 'pelican' | 'custom'
export type IntelligenceTestTriggerSource = 'manual' | 'auto'
export type IntelligenceTestVerdict = 'pass' | 'fail' | 'unknown'
export type IntelligenceTestPelicanCadence = '6h' | '12h' | 'manual'

export interface IntelligenceTestRecord {
  id: number
  account_name: string
  display_name?: string
  target_key?: string
  group_names?: string[]
  platform: string
  model: string
  runner: IntelligenceTestRunner
  runner_version: string
  effective_model: string
  artifact_name: string
  final_message: string
  reasoning_effort: IntelligenceTestEffort
  prompt: string
  status: IntelligenceTestStatus
  created_at: string
  started_at?: string
  completed_at?: string
  scheduled_at?: string
  duration_ms: number
  output?: string
  output_preview?: string
  error?: string
  probe_type?: IntelligenceTestProbeType
  trigger_source?: IntelligenceTestTriggerSource
  verdict?: IntelligenceTestVerdict
  auto_verdict?: IntelligenceTestVerdict
  verdict_reason?: string
  manual_override?: boolean
  svg_node_count?: number
}

export interface IntelligenceTestTarget {
  target_key: string
  account_id?: number
  display_name: string
  group_names?: string[]
  platform: string
  status?: string
  schedulable?: boolean
  has_proxy?: boolean
  eligible?: boolean
  next_run_at?: string
}

export interface IntelligenceTestScheduleSummary {
  enabled: boolean
  interval_minutes: number
  jitter_minutes: number
  pelican_cadence: IntelligenceTestPelicanCadence
  model: string
  reasoning_effort: IntelligenceTestEffort
}

export interface IntelligenceTestScheduleSettings extends IntelligenceTestScheduleSummary {
  dingdong_prompt: string
  dingdong_keywords: string[]
  pelican_prompt: string
  account_ids: number[]
  updated_at?: string
}

export interface CreateIntelligenceTestRequest {
  model: string
  runner?: 'codex_cli'
  reasoning_effort: IntelligenceTestEffort
  prompt: string
  probe_type?: IntelligenceTestProbeType
}

export interface IntelligenceTestList {
  is_admin?: boolean
  items: IntelligenceTestRecord[]
  targets?: IntelligenceTestTarget[]
  retention: number
  retention_hours?: number
  schedule?: IntelligenceTestScheduleSummary
}

export const DEFAULT_INTELLIGENCE_TEST_PROMPT = '生成 html，内容是 svg 绘制鹈鹕骑自行车 2D 动画，不用进行测试'
export const DEFAULT_DINGDONG_PROMPT = '叮咚鸡'
export const DEFAULT_DINGDONG_KEYWORDS = ['大狗叫', '大狗大狗叫', '大狗大狗叫叫', '大狗大狗叫叫叫']

export function isIntelligenceTestActive(record: IntelligenceTestRecord): boolean {
  return record.status === 'queued' || record.status === 'running'
}

export function resolveProbeType(record: IntelligenceTestRecord): IntelligenceTestProbeType {
  if (record.probe_type === 'dingdong' || record.probe_type === 'pelican' || record.probe_type === 'custom') {
    return record.probe_type
  }
  const prompt = (record.prompt || '').trim()
  if (prompt.includes('叮咚鸡')) return 'dingdong'
  if (prompt.includes('鹈鹕') || prompt.toLowerCase().includes('pelican')) return 'pelican'
  return 'custom'
}

export async function createIntelligenceTest(accountId: number, request: CreateIntelligenceTestRequest): Promise<IntelligenceTestRecord> {
  const { data } = await apiClient.post<IntelligenceTestRecord>(`/admin/accounts/${accountId}/intelligence-tests`, request)
  return data
}

export async function listIntelligenceTests(options?: { signal?: AbortSignal }): Promise<IntelligenceTestList> {
  const { data } = await apiClient.get<IntelligenceTestList>('/intelligence-tests', { signal: options?.signal })
  return data
}

export async function getIntelligenceTest(id: number, options?: { signal?: AbortSignal }): Promise<IntelligenceTestRecord> {
  const { data } = await apiClient.get<IntelligenceTestRecord>(`/intelligence-tests/${id}`, { signal: options?.signal })
  return data
}

export async function getIntelligenceTestSettings(options?: { signal?: AbortSignal }): Promise<IntelligenceTestScheduleSettings> {
  const { data } = await apiClient.get<IntelligenceTestScheduleSettings>('/admin/intelligence-tests/settings', { signal: options?.signal })
  return data
}

export async function updateIntelligenceTestSettings(settings: IntelligenceTestScheduleSettings): Promise<IntelligenceTestScheduleSettings> {
  const { data } = await apiClient.put<IntelligenceTestScheduleSettings>('/admin/intelligence-tests/settings', settings)
  return data
}

export async function updateIntelligenceTestVerdict(id: number, verdict: 'pass' | 'fail'): Promise<IntelligenceTestRecord> {
  const { data } = await apiClient.put<IntelligenceTestRecord>(`/admin/intelligence-tests/${id}/verdict`, { verdict })
  return data
}
