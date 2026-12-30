<template>
  <div class="space-y-3">
    <!-- Overview mode (Admin sees all targets stacked) -->
    <template v-if="selectedTargetKey === 'all'">
      <div
        v-for="row in overviewRows"
        :key="row.target.target_key"
        class="space-y-2.5 rounded-xl border border-gray-100 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/50 sm:p-4"
      >
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 pb-2.5 dark:border-dark-700">
          <button
            type="button"
            class="group flex flex-wrap items-center gap-2 text-left"
            @click="emit('open-target', row.target.target_key)"
          >
            <span class="text-sm font-semibold text-gray-900 transition-colors group-hover:text-emerald-600 dark:text-gray-100 dark:group-hover:text-emerald-400">
              {{ row.target.display_name }}
            </span>
            <span
              v-for="gName in row.target.group_names || []"
              :key="gName"
              class="rounded-md bg-white px-2 py-0.5 text-xs text-gray-500 ring-1 ring-gray-200 dark:bg-dark-800 dark:text-gray-400 dark:ring-dark-600"
            >
              {{ gName }}
            </span>
          </button>
          <div class="flex flex-wrap items-center gap-2.5 text-xs">
            <span class="rounded-full px-2 py-0.5 font-medium" :class="healthClass(row.health)">
              {{ healthLabel(row.health) }}
            </span>
            <span
              class="font-semibold tabular-nums"
              :class="row.health === 'degraded' ? 'text-rose-600 dark:text-rose-400' : 'text-gray-900 dark:text-gray-100'"
            >
              {{ row.passRate.rate !== null ? `${row.passRate.rate.toFixed(1)}%` : '—' }}
            </span>
            <span class="tabular-nums text-gray-500 dark:text-gray-400">
              {{ t('intelligenceTests.dayPassSummary', { passed: row.passRate.passed, total: row.passRate.total }) }}
            </span>
          </div>
        </div>

        <!-- 24h overview: two clean rows -->
        <div v-if="windowHours === 24" class="space-y-2">
          <div
            v-for="half in splitHalfRows(row.slots)"
            :key="half.key"
            class="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-3"
          >
            <div class="flex shrink-0 items-center justify-between gap-2 sm:w-20 sm:flex-col sm:items-start sm:gap-0">
              <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ half.label }}</span>
              <span class="text-xs tabular-nums text-gray-500 dark:text-gray-400">{{ half.range }}</span>
            </div>
            <div class="min-w-0 flex-1 px-1.5 py-1.5">
              <div :class="halfGridClass">
                <div v-for="slot in half.slots" :key="slot.slotIndex" class="flex items-center justify-center">
                  <button
                    v-if="slot.record"
                    type="button"
                    class="dot-btn relative inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px]"
                    :class="dotClasses(slot.record)"
                    :aria-pressed="selectedTestId === slot.record.id"
                    :aria-label="dotAriaLabel(slot.record, row.target.display_name)"
                    :data-testid="`intelligence-test-record-${slot.record.id}`"
                    @click="emit('select', slot.record.id)"
                    @mouseenter="showTooltip($event, slot.record, row.target.display_name)"
                    @mousemove="moveTooltip($event)"
                    @mouseleave="hideTooltip"
                  >
                    <span
                      v-if="isPelican(slot.record)"
                      class="pointer-events-none absolute -right-1 -top-1 h-2 w-2 rounded-full bg-amber-400 ring-1 ring-white dark:ring-dark-800"
                    />
                  </button>
                  <span
                    v-else
                    class="inline-block h-4 w-4 rounded-[5px] border border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800"
                    :title="emptySlotTitle(slot.slotTimeMs)"
                  />
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 72h overview: 3 side-by-side daily cards (zero horizontal scroll) -->
        <div v-else class="grid grid-cols-1 gap-3 lg:grid-cols-3">
          <div
            v-for="day in row.daysOrdered"
            :key="day.key"
            class="rounded-lg border border-gray-200/80 bg-white p-2.5 dark:border-dark-700 dark:bg-dark-800"
          >
            <div class="mb-2 flex items-center justify-between gap-2 text-xs">
              <span class="font-medium text-gray-800 dark:text-gray-200">{{ dayLabel(day.dayOffset) }}</span>
              <span class="tabular-nums text-gray-500 dark:text-gray-400">{{ day.rate !== null ? `${day.rate.toFixed(1)}%` : '—' }}</span>
            </div>
            <div class="dot-grid-day12 gap-x-1 gap-y-2 px-1 py-1">
              <div v-for="slot in day.slots" :key="slot.slotIndex" class="flex items-center justify-center">
                <button
                  v-if="slot.record"
                  type="button"
                  class="dot-btn relative inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[4px]"
                  :class="dotClasses(slot.record)"
                  :aria-pressed="selectedTestId === slot.record.id"
                  :aria-label="dotAriaLabel(slot.record, row.target.display_name)"
                  :data-testid="`intelligence-test-record-${slot.record.id}`"
                  @click="emit('select', slot.record.id)"
                  @mouseenter="showTooltip($event, slot.record, row.target.display_name)"
                  @mousemove="moveTooltip($event)"
                  @mouseleave="hideTooltip"
                >
                  <span
                    v-if="isPelican(slot.record)"
                    class="pointer-events-none absolute -right-1 -top-1 h-2 w-2 rounded-full bg-amber-400 ring-1 ring-white dark:ring-dark-800"
                  />
                </button>
                <span
                  v-else
                  class="inline-block h-3.5 w-3.5 rounded-[4px] border border-gray-200 bg-gray-50 dark:border-dark-600 dark:bg-dark-900"
                  :title="emptySlotTitle(slot.slotTimeMs)"
                />
              </div>
            </div>
          </div>
        </div>
      </div>

      <p class="pt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.overviewHint') }}</p>
    </template>

    <!-- Single target mode -->
    <template v-else-if="singleTarget">
      <template v-if="windowHours === 24">
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
          <span>{{ t('intelligenceTests.slotSummary24h', { count: singleSlots.length }) }}</span>
          <span>{{ t('intelligenceTests.slotSummaryHint') }}</span>
        </div>
        <div class="rounded-xl border border-gray-100 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/50 sm:p-4">
          <div class="space-y-2.5">
            <div
              v-for="half in splitHalfRows(singleSlots)"
              :key="half.key"
              class="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-3"
            >
              <div class="flex shrink-0 items-center justify-between gap-2 sm:w-20 sm:flex-col sm:items-start sm:gap-0">
                <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ half.label }}</span>
                <span class="text-xs tabular-nums text-gray-500 dark:text-gray-400">{{ half.range }}</span>
              </div>
              <div class="min-w-0 flex-1 px-1.5 py-1.5">
                <div :class="halfGridClass">
                  <div v-for="slot in half.slots" :key="slot.slotIndex" class="flex items-center justify-center">
                    <button
                      v-if="slot.record"
                      type="button"
                      class="dot-btn relative inline-flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-[5px]"
                      :class="dotClasses(slot.record)"
                      :aria-pressed="selectedTestId === slot.record.id"
                      :aria-label="dotAriaLabel(slot.record, singleTarget.display_name)"
                      :data-testid="`intelligence-test-record-${slot.record.id}`"
                      @click="emit('select', slot.record.id)"
                      @mouseenter="showTooltip($event, slot.record, singleTarget.display_name)"
                      @mousemove="moveTooltip($event)"
                      @mouseleave="hideTooltip"
                    >
                      <span
                        v-if="isPelican(slot.record)"
                        class="pointer-events-none absolute -right-1 -top-1 h-2 w-2 rounded-full bg-amber-400 ring-1 ring-white dark:ring-dark-800"
                      />
                    </button>
                    <span
                      v-else
                      class="inline-block h-[18px] w-[18px] rounded-[5px] border border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800"
                      :title="emptySlotTitle(slot.slotTimeMs)"
                    />
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </template>

      <template v-else>
        <div
          v-for="day in singleDays"
          :key="day.key"
          class="space-y-2.5 rounded-xl border border-gray-100 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/50 sm:p-4"
        >
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 pb-2 dark:border-dark-700">
            <span class="text-xs font-semibold text-gray-900 dark:text-gray-100">{{ dayLabel(day.dayOffset) }}</span>
            <div class="flex items-center gap-2 text-xs tabular-nums">
              <span class="font-semibold text-gray-900 dark:text-gray-100">{{ day.rate !== null ? `${day.rate.toFixed(1)}%` : '—' }}</span>
              <span class="text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.dayPassSummary', { passed: day.passed, total: day.total }) }}</span>
            </div>
          </div>
          <div class="space-y-2">
            <div
              v-for="half in splitHalfRows(day.slots)"
              :key="half.key"
              class="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-3"
            >
              <div class="flex shrink-0 items-center justify-between gap-2 sm:w-20 sm:flex-col sm:items-start sm:gap-0">
                <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ half.label }}</span>
                <span class="text-xs tabular-nums text-gray-500 dark:text-gray-400">{{ half.range }}</span>
              </div>
              <div class="min-w-0 flex-1 px-1.5 py-1.5">
                <div :class="halfGridClass">
                  <div v-for="slot in half.slots" :key="slot.slotIndex" class="flex items-center justify-center">
                    <button
                      v-if="slot.record"
                      type="button"
                      class="dot-btn relative inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px]"
                      :class="dotClasses(slot.record)"
                      :aria-pressed="selectedTestId === slot.record.id"
                      :aria-label="dotAriaLabel(slot.record, singleTarget.display_name)"
                      :data-testid="`intelligence-test-record-${slot.record.id}`"
                      @click="emit('select', slot.record.id)"
                      @mouseenter="showTooltip($event, slot.record, singleTarget.display_name)"
                      @mousemove="moveTooltip($event)"
                      @mouseleave="hideTooltip"
                    >
                      <span
                        v-if="isPelican(slot.record)"
                        class="pointer-events-none absolute -right-1 -top-1 h-2 w-2 rounded-full bg-amber-400 ring-1 ring-white dark:ring-dark-800"
                      />
                    </button>
                    <span
                      v-else
                      class="inline-block h-4 w-4 rounded-[5px] border border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800"
                      :title="emptySlotTitle(slot.slotTimeMs)"
                    />
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </template>
    </template>

    <!-- Viewport-clamped hover tooltip -->
    <Teleport to="body">
      <div
        v-if="tooltip"
        class="pointer-events-none fixed z-[80] max-w-[270px] rounded-xl border border-gray-200 bg-white px-3 py-2.5 text-xs shadow-xl dark:border-dark-600 dark:bg-dark-800"
        :style="{ left: `${tooltip.x}px`, top: `${tooltip.y}px` }"
      >
        <div class="flex items-center justify-between gap-3">
          <span class="truncate font-semibold text-gray-900 dark:text-gray-100">{{ tooltip.targetName }}</span>
          <span class="shrink-0 tabular-nums text-gray-500 dark:text-gray-400">{{ tooltip.time }}</span>
        </div>
        <div class="mt-1 flex flex-wrap items-center justify-between gap-2">
          <span class="text-gray-500 dark:text-gray-400">{{ tooltip.probeLabel }}</span>
          <span
            v-if="tooltip.offsetLabel"
            class="rounded bg-gray-100 px-1.5 py-0.5 tabular-nums text-gray-600 dark:bg-dark-700 dark:text-gray-300"
          >
            {{ tooltip.offsetLabel }}
          </span>
          <span class="font-medium" :class="tooltip.verdictClass">{{ tooltip.verdictText }}</span>
        </div>
        <div
          v-if="tooltip.snippet || tooltip.duration"
          class="mt-1.5 flex items-center justify-between gap-3 border-t border-gray-100 pt-1.5 text-gray-500 dark:border-dark-700 dark:text-gray-400"
        >
          <span class="truncate">{{ tooltip.snippet || '—' }}</span>
          <span class="shrink-0 tabular-nums">{{ tooltip.duration }}</span>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  isIntelligenceTestActive,
  resolveProbeType,
  type IntelligenceTestRecord,
  type IntelligenceTestTarget
} from '@/api/intelligenceTests'
import {
  buildMatrixSlots,
  classifyTargetHealth,
  computeJitterOffsetMinutes,
  computePassRate,
  matchesProbeFilter,
  resolveEffectiveVerdict,
  splitMatrixIntoDays,
  type IntelligenceMatrixFilter,
  type IntelligenceMatrixSlot,
  type IntelligenceTargetHealth
} from '@/utils/intelligenceTestMatrix'

const props = defineProps<{
  targets: IntelligenceTestTarget[]
  records: IntelligenceTestRecord[]
  selectedTargetKey: string
  selectedTestId: number | null
  windowHours: 24 | 72
  intervalMinutes: number
  probeFilter: IntelligenceMatrixFilter
  nowMs: number
}>()

const emit = defineEmits<{
  (event: 'select', id: number): void
  (event: 'open-target', targetKey: string): void
}>()

const { t, locale } = useI18n()

const tooltip = ref<{
  x: number
  y: number
  targetName: string
  time: string
  probeLabel: string
  offsetLabel: string
  verdictText: string
  verdictClass: string
  snippet: string
  duration: string
} | null>(null)

const recordsByTarget = computed(() => {
  const map = new Map<string, IntelligenceTestRecord[]>()
  for (const rec of props.records) {
    const key = rec.target_key || 'account:0'
    const list = map.get(key)
    if (list) list.push(rec)
    else map.set(key, [rec])
  }
  return map
})

const halfGridClass = computed(() =>
  props.intervalMinutes === 30
    ? 'dot-grid-24 gap-x-1.5 gap-y-2.5'
    : 'dot-grid-12 gap-x-2 gap-y-2.5'
)

const overviewRows = computed(() =>
  props.targets.map((target) => {
    const targetRecords = recordsByTarget.value.get(target.target_key) ?? []
    const slots = buildMatrixSlots(targetRecords, props.windowHours, props.intervalMinutes, props.nowMs)
    const days = props.windowHours === 72 ? splitMatrixIntoDays(slots, props.intervalMinutes) : []
    return {
      target,
      records: targetRecords,
      slots,
      daysOrdered: [...days].reverse(), // oldest -> newest in 3 columns
      passRate: computePassRate(targetRecords, props.windowHours, props.nowMs),
      health: classifyTargetHealth(targetRecords, props.nowMs)
    }
  })
)

const singleTarget = computed(() =>
  props.targets.find((item) => item.target_key === props.selectedTargetKey) ?? null
)

const singleRecords = computed(() =>
  singleTarget.value ? (recordsByTarget.value.get(singleTarget.value.target_key) ?? []) : []
)

const singleSlots = computed(() =>
  buildMatrixSlots(singleRecords.value, props.windowHours, props.intervalMinutes, props.nowMs)
)

const singleDays = computed(() =>
  splitMatrixIntoDays(singleSlots.value, props.intervalMinutes)
)

function isPelican(record: IntelligenceTestRecord): boolean {
  return resolveProbeType(record) === 'pelican'
}

function dotClasses(record: IntelligenceTestRecord): string[] {
  const classes: string[] = []
  if (isIntelligenceTestActive(record)) {
    classes.push('bg-sky-500', 'dot-running')
  } else {
    const verdict = resolveEffectiveVerdict(record)
    if (verdict === 'pass') classes.push('bg-emerald-500')
    else if (verdict === 'fail') classes.push('bg-rose-500')
    else classes.push('bg-amber-400')
  }
  if (props.selectedTestId === record.id) classes.push('dot-selected')
  if (!matchesProbeFilter(record, props.probeFilter)) classes.push('opacity-20')
  return classes
}

function healthClass(health: IntelligenceTargetHealth): string {
  if (health === 'degraded') return 'bg-rose-500/15 text-rose-600 dark:text-rose-400'
  if (health === 'watch') return 'bg-amber-500/15 text-amber-700 dark:text-amber-300'
  if (health === 'healthy') return 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
  return 'bg-gray-200/70 text-gray-600 dark:bg-dark-700 dark:text-gray-400'
}

function healthLabel(health: IntelligenceTargetHealth): string {
  if (health === 'degraded') return t('intelligenceTests.healthDegraded')
  if (health === 'watch') return t('intelligenceTests.healthWatch')
  if (health === 'healthy') return t('intelligenceTests.healthHealthy')
  return t('intelligenceTests.healthEmpty')
}

function dayLabel(dayOffset: number): string {
  const date = new Date(props.nowMs - dayOffset * 24 * 60 * 60 * 1000)
  const mmdd = `${String(date.getMonth() + 1).padStart(2, '0')}/${String(date.getDate()).padStart(2, '0')}`
  if (dayOffset === 0) return `${t('intelligenceTests.dayToday')} · ${mmdd}`
  if (dayOffset === 1) return `${t('intelligenceTests.dayYesterday')} · ${mmdd}`
  return `${t('intelligenceTests.dayTwoDaysAgo')} · ${mmdd}`
}

function formatTimeHHMM(ms: number): string {
  const d = new Date(ms)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

function formatShortDateTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${String(d.getMonth() + 1).padStart(2, '0')}/${String(d.getDate()).padStart(2, '0')} ${formatTimeHHMM(d.getTime())}`
}

function splitHalfRows(slots: IntelligenceMatrixSlot[]) {
  if (slots.length <= 12) {
    return [
      {
        key: 'all',
        label: t('intelligenceTests.halfDayRecent'),
        range: slots.length ? `${formatTimeHHMM(slots[0]!.slotTimeMs)}–${formatTimeHHMM(slots[slots.length - 1]!.slotTimeMs)}` : '',
        slots
      }
    ]
  }
  const mid = Math.ceil(slots.length / 2)
  const first = slots.slice(0, mid)
  const second = slots.slice(mid)
  return [
    {
      key: 'first',
      label: t('intelligenceTests.halfDayFirst'),
      range: `${formatTimeHHMM(first[0]!.slotTimeMs)}–${formatTimeHHMM(first[first.length - 1]!.slotTimeMs)}`,
      slots: first
    },
    {
      key: 'second',
      label: t('intelligenceTests.halfDayRecent'),
      range: `${formatTimeHHMM(second[0]!.slotTimeMs)}–${formatTimeHHMM(second[second.length - 1]!.slotTimeMs)}`,
      slots: second
    }
  ]
}

function emptySlotTitle(ms: number): string {
  const d = new Date(ms)
  return `${t('intelligenceTests.legendEmpty')} · ${d.toLocaleString(locale.value)}`
}

function probeShortLabel(record: IntelligenceTestRecord): string {
  const type = resolveProbeType(record)
  if (type === 'dingdong') return t('intelligenceTests.probeShortDingdong')
  if (type === 'pelican') return t('intelligenceTests.probeShortPelican')
  return t('intelligenceTests.probeShortCustom')
}

function dotAriaLabel(record: IntelligenceTestRecord, targetName: string): string {
  const verdict = isIntelligenceTestActive(record)
    ? t(`intelligenceTests.statuses.${record.status}`)
    : resolveEffectiveVerdict(record) === 'pass'
    ? t('intelligenceTests.verdictPass')
    : resolveEffectiveVerdict(record) === 'fail'
    ? t('intelligenceTests.verdictFail')
    : t('intelligenceTests.verdictUnknown')
  return `${targetName} ${formatShortDateTime(record.created_at)} ${probeShortLabel(record)} ${verdict}`
}

function formatDuration(ms: number): string {
  if (!ms || ms <= 0) return ''
  const totalSec = ms / 1000
  if (totalSec >= 60) {
    return t('intelligenceTests.durationMinutesSeconds', {
      minutes: Math.floor(totalSec / 60),
      seconds: Math.round(totalSec % 60)
    })
  }
  return t('intelligenceTests.durationSeconds', { seconds: totalSec.toFixed(1) })
}

function clampPosition(clientX: number, clientY: number) {
  const maxW = 280
  const maxH = 110
  let x = clientX + 14
  let y = clientY - maxH - 12
  if (typeof window !== 'undefined') {
    if (x + maxW > window.innerWidth - 12) x = window.innerWidth - maxW - 12
    if (x < 12) x = 12
    if (y < 12) y = clientY + 18
  }
  return { x, y }
}

function showTooltip(event: MouseEvent, record: IntelligenceTestRecord, targetName: string) {
  const pos = clampPosition(event.clientX, event.clientY)
  const offset = computeJitterOffsetMinutes(record)
  const active = isIntelligenceTestActive(record)
  const verdict = resolveEffectiveVerdict(record)
  let verdictText = t('intelligenceTests.verdictUnknown')
  let verdictClass = 'text-amber-600 dark:text-amber-400'
  if (active) {
    verdictText = t(`intelligenceTests.statuses.${record.status}`)
    verdictClass = 'text-sky-600 dark:text-sky-400'
  } else if (verdict === 'pass') {
    verdictText = t('intelligenceTests.verdictPass')
    verdictClass = 'text-emerald-600 dark:text-emerald-400'
  } else if (verdict === 'fail') {
    verdictText = t('intelligenceTests.verdictFail')
    verdictClass = 'text-rose-600 dark:text-rose-400'
  }
  tooltip.value = {
    x: pos.x,
    y: pos.y,
    targetName,
    time: formatShortDateTime(record.created_at),
    probeLabel: probeShortLabel(record),
    offsetLabel: offset !== null ? t('intelligenceTests.tooltipOffset', { offset: offset > 0 ? `+${offset}` : `${offset}` }) : '',
    verdictText,
    verdictClass,
    snippet: record.output_preview || record.verdict_reason || '',
    duration: active ? '' : formatDuration(record.duration_ms)
  }
}

function moveTooltip(event: MouseEvent) {
  if (!tooltip.value) return
  const pos = clampPosition(event.clientX, event.clientY)
  tooltip.value = { ...tooltip.value, x: pos.x, y: pos.y }
}

function hideTooltip() {
  tooltip.value = null
}
</script>

<style scoped>
.dot-btn {
  transition: transform 120ms ease, box-shadow 120ms ease, opacity 120ms ease;
}
.dot-btn:hover {
  transform: scale(1.18);
  z-index: 10;
}
.dot-selected {
  transform: scale(1.18);
  z-index: 12;
  box-shadow: 0 0 0 2px #ffffff, 0 0 0 4px #10b981;
}
:global(.dark) .dot-selected {
  box-shadow: 0 0 0 2px #1e293b, 0 0 0 4px #10b981;
}
.dot-grid-24 {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
}
@media (min-width: 900px) {
  .dot-grid-24 {
    grid-template-columns: repeat(24, minmax(0, 1fr));
  }
}
.dot-grid-12 {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
}
@media (min-width: 640px) {
  .dot-grid-12 {
    grid-template-columns: repeat(12, minmax(0, 1fr));
  }
}
.dot-grid-day12 {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
}
@keyframes intelligenceDotPulse {
  0%, 100% {
    opacity: 1;
    transform: scale(1);
  }
  50% {
    opacity: 0.45;
    transform: scale(0.86);
  }
}
.dot-running {
  animation: intelligenceDotPulse 1.15s ease-in-out infinite;
}
</style>
