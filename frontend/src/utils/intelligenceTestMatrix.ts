import {
  isIntelligenceTestActive,
  resolveProbeType,
  type IntelligenceTestProbeType,
  type IntelligenceTestRecord,
  type IntelligenceTestVerdict
} from '@/api/intelligenceTests'

export type IntelligenceMatrixFilter = 'all' | 'dingdong' | 'pelican'
export type IntelligenceTargetHealth = 'healthy' | 'watch' | 'degraded' | 'empty'

export interface IntelligenceMatrixSlot {
  slotIndex: number // 0 = newest slot, higher = older
  slotTimeMs: number
  record: IntelligenceTestRecord | null
}

export interface IntelligenceMatrixDay {
  key: string
  dayOffset: number // 0 = today (last 24h), 1 = yesterday (24-48h ago), 2 = 2 days ago (48-72h ago)
  slots: IntelligenceMatrixSlot[]
  total: number
  passed: number
  rate: number | null
}

export interface IntelligencePassRate {
  total: number
  passed: number
  failed: number
  rate: number | null
}

export function getRecordAnchorTimeMs(record: IntelligenceTestRecord): number {
  const raw = record.scheduled_at || record.created_at
  const ms = Date.parse(raw)
  return Number.isNaN(ms) ? 0 : ms
}

export function getRecordActualTimeMs(record: IntelligenceTestRecord): number {
  const ms = Date.parse(record.created_at)
  return Number.isNaN(ms) ? 0 : ms
}

export function computeJitterOffsetMinutes(record: IntelligenceTestRecord): number | null {
  if (record.trigger_source !== 'auto' || !record.scheduled_at) return null
  const actualMs = Date.parse(record.created_at)
  const scheduledMs = Date.parse(record.scheduled_at)
  if (Number.isNaN(actualMs) || Number.isNaN(scheduledMs)) return null
  const diff = Math.round((actualMs - scheduledMs) / 60000)
  return diff === 0 ? null : diff
}

export function resolveEffectiveVerdict(record: IntelligenceTestRecord): IntelligenceTestVerdict {
  if (record.verdict === 'pass' || record.verdict === 'fail') return record.verdict
  if (record.status === 'failed') return 'fail'
  return 'unknown'
}

export function matchesProbeFilter(record: IntelligenceTestRecord, filter: IntelligenceMatrixFilter): boolean {
  if (filter === 'all') return true
  return resolveProbeType(record) === filter
}

export function pickSlotWinner(existing: IntelligenceTestRecord | null, candidate: IntelligenceTestRecord): IntelligenceTestRecord {
  if (!existing) return candidate
  const existingActive = isIntelligenceTestActive(existing)
  const candidateActive = isIntelligenceTestActive(candidate)
  if (candidateActive && !existingActive) return candidate
  if (existingActive && !candidateActive) return existing

  const existingFailed = resolveEffectiveVerdict(existing) === 'fail'
  const candidateFailed = resolveEffectiveVerdict(candidate) === 'fail'
  if (candidateFailed && !existingFailed) return candidate
  if (existingFailed && !candidateFailed) return existing

  const existingType: IntelligenceTestProbeType = resolveProbeType(existing)
  const candidateType: IntelligenceTestProbeType = resolveProbeType(candidate)
  if (candidateType === 'pelican' && existingType !== 'pelican') return candidate
  if (existingType === 'pelican' && candidateType !== 'pelican') return existing

  return getRecordActualTimeMs(candidate) >= getRecordActualTimeMs(existing) ? candidate : existing
}

export function buildMatrixSlots(
  records: IntelligenceTestRecord[],
  windowHours: 24 | 72,
  intervalMinutes: number,
  nowMs: number = Date.now()
): IntelligenceMatrixSlot[] {
  const safeIntervalMin = intervalMinutes === 60 || intervalMinutes === 120 ? intervalMinutes : 30
  const bucketMs = safeIntervalMin * 60 * 1000
  const slotCount = Math.max(1, Math.round((windowHours * 60) / safeIntervalMin))
  const windowStartMs = nowMs - slotCount * bucketMs

  const winners = new Map<number, IntelligenceTestRecord>()
  for (const rec of records) {
    const t = getRecordAnchorTimeMs(rec)
    if (t <= 0 && !isIntelligenceTestActive(rec)) continue
    let idx = 0
    if (t > 0) {
      if (t < windowStartMs - bucketMs / 2) continue
      idx = Math.floor((nowMs - t) / bucketMs)
      if (idx < 0) idx = 0
      if (idx >= slotCount) idx = slotCount - 1
    }
    winners.set(idx, pickSlotWinner(winners.get(idx) ?? null, rec))
  }

  // Chronological order: oldest -> newest
  const slots: IntelligenceMatrixSlot[] = []
  for (let idx = slotCount - 1; idx >= 0; idx -= 1) {
    slots.push({
      slotIndex: idx,
      slotTimeMs: nowMs - idx * bucketMs,
      record: winners.get(idx) ?? null
    })
  }
  return slots
}

export function splitMatrixIntoDays(
  slots: IntelligenceMatrixSlot[],
  intervalMinutes: number
): IntelligenceMatrixDay[] {
  const safeIntervalMin = intervalMinutes === 60 || intervalMinutes === 120 ? intervalMinutes : 30
  const slotsPerDay = Math.max(1, Math.round((24 * 60) / safeIntervalMin))
  const days: IntelligenceMatrixDay[] = []
  const maxDayOffset = Math.max(0, Math.ceil(slots.length / slotsPerDay) - 1)

  for (let dayOffset = 0; dayOffset <= maxDayOffset; dayOffset += 1) {
    const minSlot = dayOffset * slotsPerDay
    const maxSlot = (dayOffset + 1) * slotsPerDay - 1
    const daySlots = slots.filter((s) => s.slotIndex >= minSlot && s.slotIndex <= maxSlot)
    let total = 0
    let passed = 0
    for (const s of daySlots) {
      if (!s.record || isIntelligenceTestActive(s.record)) continue
      const v = resolveEffectiveVerdict(s.record)
      if (v === 'pass' || v === 'fail') {
        total += 1
        if (v === 'pass') passed += 1
      }
    }
    days.push({
      key: `day-${dayOffset}`,
      dayOffset,
      slots: daySlots,
      total,
      passed,
      rate: total > 0 ? (passed / total) * 100 : null
    })
  }
  return days
}

export function computePassRate(
  records: IntelligenceTestRecord[],
  windowHours: 24 | 72,
  nowMs: number = Date.now()
): IntelligencePassRate {
  const cutoff = nowMs - windowHours * 60 * 60 * 1000
  let total = 0
  let passed = 0
  for (const rec of records) {
    if (isIntelligenceTestActive(rec)) continue
    const t = getRecordAnchorTimeMs(rec)
    if (t > 0 && t < cutoff) continue
    const verdict = resolveEffectiveVerdict(rec)
    if (verdict === 'pass' || verdict === 'fail') {
      total += 1
      if (verdict === 'pass') passed += 1
    }
  }
  return {
    total,
    passed,
    failed: total - passed,
    rate: total > 0 ? (passed / total) * 100 : null
  }
}

export function classifyTargetHealth(
  records: IntelligenceTestRecord[],
  nowMs: number = Date.now()
): IntelligenceTargetHealth {
  const cutoff = nowMs - 24 * 60 * 60 * 1000
  const finished = records
    .filter((rec) => {
      if (isIntelligenceTestActive(rec)) return false
      const t = getRecordAnchorTimeMs(rec)
      if (t > 0 && t < cutoff) return false
      const v = resolveEffectiveVerdict(rec)
      return v === 'pass' || v === 'fail'
    })
    .sort((a, b) => getRecordActualTimeMs(b) - getRecordActualTimeMs(a))

  if (!finished.length) return 'empty'
  const recentSix = finished.slice(0, 6)
  const recentFails = recentSix.filter((r) => resolveEffectiveVerdict(r) === 'fail').length
  const totalPassed = finished.filter((r) => resolveEffectiveVerdict(r) === 'pass').length
  const rate = (totalPassed / finished.length) * 100

  if (recentFails >= 3 || rate < 80) return 'degraded'
  if (recentFails >= 1 || rate < 95) return 'watch'
  return 'healthy'
}
