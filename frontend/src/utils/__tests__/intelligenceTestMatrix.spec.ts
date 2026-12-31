import { describe, expect, it } from 'vitest'
import type { IntelligenceTestRecord } from '@/api/intelligenceTests'
import {
  buildMatrixSlots,
  classifyTargetHealth,
  computeJitterOffsetMinutes,
  computePassRate,
  matchesProbeFilter,
  splitMatrixIntoDays
} from '../intelligenceTestMatrix'

function makeRecord(overrides: Partial<IntelligenceTestRecord> = {}): IntelligenceTestRecord {
  return {
    id: 1,
    account_name: 'Group A',
    platform: 'openai',
    model: 'gpt-6.3-astra',
    runner: 'codex_cli',
    runner_version: '0.160.0',
    effective_model: '',
    artifact_name: '',
    final_message: '',
    reasoning_effort: 'xhigh',
    prompt: '叮咚鸡',
    status: 'succeeded',
    created_at: '2026-12-30T13:30:00Z',
    duration_ms: 5000,
    probe_type: 'dingdong',
    trigger_source: 'auto',
    verdict: 'pass',
    ...overrides
  }
}

describe('intelligenceTestMatrix', () => {
  const nowMs = Date.parse('2026-12-30T14:00:00Z')

  it('builds 48 slots for 24h at 30m cadence and prioritizes running > fail > pelican > latest', () => {
    const olderDing = makeRecord({ id: 1, created_at: '2026-12-30T13:31:00Z', scheduled_at: '2026-12-30T13:30:00Z', probe_type: 'dingdong' })
    const failedDing = makeRecord({ id: 4, created_at: '2026-12-30T13:31:30Z', scheduled_at: '2026-12-30T13:30:00Z', probe_type: 'dingdong', verdict: 'fail' })
    const laterPassDing = makeRecord({ id: 5, created_at: '2026-12-30T13:34:00Z', scheduled_at: '2026-12-30T13:30:00Z', probe_type: 'dingdong', verdict: 'pass' })
    const pelican = makeRecord({ id: 2, created_at: '2026-12-30T13:35:00Z', scheduled_at: '2026-12-30T13:30:00Z', probe_type: 'pelican' })
    const running = makeRecord({ id: 3, created_at: '2026-12-30T13:32:00Z', scheduled_at: '2026-12-30T13:30:00Z', status: 'running', verdict: 'unknown' })

    const slotsWithoutRunning = buildMatrixSlots([olderDing, pelican], 24, 30, nowMs)
    expect(slotsWithoutRunning).toHaveLength(48)
    const slot1 = slotsWithoutRunning.find((s) => s.slotIndex === 1)
    expect(slot1?.record?.id).toBe(2)

    const slotsWithFailAndLaterPass = buildMatrixSlots([failedDing, laterPassDing, pelican], 24, 30, nowMs)
    expect(slotsWithFailAndLaterPass.find((s) => s.slotIndex === 1)?.record?.id).toBe(4)

    const slotsWithRunning = buildMatrixSlots([failedDing, pelican, running], 24, 30, nowMs)
    expect(slotsWithRunning.find((s) => s.slotIndex === 1)?.record?.id).toBe(3)
  })

  it('splits 72h slots into 3 daily buckets with per-day pass rates', () => {
    const records = [
      makeRecord({ id: 1, created_at: '2026-12-30T13:30:00Z', verdict: 'pass' }),
      makeRecord({ id: 2, created_at: '2026-12-29T10:00:00Z', verdict: 'fail' }),
      makeRecord({ id: 3, created_at: '2026-12-29T11:00:00Z', verdict: 'pass' }),
      makeRecord({ id: 4, created_at: '2026-12-28T05:00:00Z', verdict: 'pass' })
    ]
    const slots = buildMatrixSlots(records, 72, 60, nowMs)
    expect(slots).toHaveLength(72)
    const days = splitMatrixIntoDays(slots, 60)
    expect(days).toHaveLength(3)
    expect(days[0]!.total).toBe(1)
    expect(days[0]!.rate).toBe(100)
    expect(days[1]!.total).toBe(2)
    expect(days[1]!.rate).toBe(50)
    expect(days[2]!.total).toBe(1)
    expect(days[2]!.rate).toBe(100)
  })

  it('computes jitter offsets only for automated runs with scheduled_at', () => {
    expect(computeJitterOffsetMinutes(makeRecord({ trigger_source: 'auto', scheduled_at: '2026-12-30T13:30:00Z', created_at: '2026-12-30T13:34:00Z' }))).toBe(4)
    expect(computeJitterOffsetMinutes(makeRecord({ trigger_source: 'auto', scheduled_at: '2026-12-30T13:30:00Z', created_at: '2026-12-30T13:27:00Z' }))).toBe(-3)
    expect(computeJitterOffsetMinutes(makeRecord({ trigger_source: 'manual', scheduled_at: '2026-12-30T13:30:00Z', created_at: '2026-12-30T13:34:00Z' }))).toBeNull()
    expect(computeJitterOffsetMinutes(makeRecord({ trigger_source: 'auto', scheduled_at: undefined }))).toBeNull()
  })

  it('computes pass rate, target health, and probe filter matching', () => {
    const records = [
      makeRecord({ id: 1, created_at: '2026-12-30T13:50:00Z', verdict: 'fail' }),
      makeRecord({ id: 2, created_at: '2026-12-30T13:20:00Z', verdict: 'fail' }),
      makeRecord({ id: 3, created_at: '2026-12-30T12:50:00Z', verdict: 'fail' }),
      makeRecord({ id: 4, created_at: '2026-12-30T12:20:00Z', verdict: 'pass', probe_type: 'pelican' })
    ]
    expect(computePassRate(records, 24, nowMs)).toEqual({ total: 4, passed: 1, failed: 3, rate: 25 })
    expect(classifyTargetHealth(records, nowMs)).toBe('degraded')
    expect(classifyTargetHealth([], nowMs)).toBe('empty')
    expect(matchesProbeFilter(records[0]!, 'dingdong')).toBe(true)
    expect(matchesProbeFilter(records[0]!, 'pelican')).toBe(false)
    expect(matchesProbeFilter(records[3]!, 'pelican')).toBe(true)
  })
})
