<template>
  <BaseDialog :show="show" :title="t('intelligenceTests.scheduleSettings')" width="wide" @close="emit('close')">
    <div v-if="loading" class="py-10 text-center text-sm text-gray-500">{{ t('common.loading') }}</div>
    <form v-else id="intelligence-schedule-form" class="space-y-5 text-sm" @submit.prevent="save">
      <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleSettingsSubtitle') }}</p>

      <div v-if="errorMsg" role="alert" class="rounded-xl bg-red-50 p-3 text-xs text-red-700 dark:bg-red-900/20 dark:text-red-300">
        {{ errorMsg }}
      </div>

      <!-- Enabled switch -->
      <div class="flex items-center justify-between gap-4 rounded-xl border border-gray-200 bg-gray-50 p-3.5 dark:border-dark-600 dark:bg-dark-700/60">
        <div>
          <p class="font-medium text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.scheduleEnabled') }}</p>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleEnabledHint') }}</p>
        </div>
        <label class="relative inline-flex cursor-pointer items-center">
          <input v-model="form.enabled" type="checkbox" class="peer sr-only" data-testid="schedule-enabled-toggle" />
          <span class="h-6 w-11 rounded-full bg-gray-300 transition peer-checked:bg-emerald-500 dark:bg-dark-500" />
          <span class="absolute left-0.5 top-0.5 h-5 w-5 rounded-full bg-white shadow transition peer-checked:translate-x-5" />
        </label>
      </div>

      <!-- Interval -->
      <div class="space-y-2">
        <label class="block text-xs font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.scheduleInterval') }}</label>
        <div class="grid grid-cols-3 gap-2">
          <button
            v-for="mins in [30, 60, 120]"
            :key="mins"
            type="button"
            class="rounded-xl border px-3 py-2 text-xs font-medium transition"
            :class="form.interval_minutes === mins
              ? 'border-emerald-500 bg-emerald-50 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300'
              : 'border-gray-200 bg-white text-gray-600 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400'"
            @click="form.interval_minutes = mins"
          >
            {{ formatIntervalOption(mins) }}
          </button>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleIntervalHint') }}</p>
      </div>

      <!-- Random jitter -->
      <div class="space-y-2">
        <label class="block text-xs font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.scheduleJitter') }}</label>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <button
            v-for="opt in jitterOptions"
            :key="opt.value"
            type="button"
            class="rounded-xl border px-2.5 py-2 text-xs font-medium transition"
            :class="form.jitter_minutes === opt.value
              ? 'border-emerald-500 bg-emerald-50 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300'
              : 'border-gray-200 bg-white text-gray-600 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400'"
            @click="form.jitter_minutes = opt.value"
          >
            {{ opt.label }}
          </button>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleJitterHint') }}</p>
      </div>

      <!-- Model & reasoning effort -->
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label class="block space-y-1.5">
          <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.model') }}</span>
          <input
            v-model="form.model"
            type="text"
            required
            placeholder="gpt-6.3-astra"
            class="input w-full text-xs"
          />
        </label>
        <label class="block space-y-1.5">
          <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.reasoningEffort') }}</span>
          <select v-model="form.reasoning_effort" class="input w-full text-xs">
            <option v-for="eff in efforts" :key="eff" :value="eff">{{ t(`intelligenceTests.efforts.${eff}`) }}</option>
          </select>
        </label>
      </div>

      <!-- Dingdong rules -->
      <div class="space-y-2.5 rounded-xl border border-gray-200 bg-gray-50 p-3.5 dark:border-dark-600 dark:bg-dark-700/40">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-xs font-medium text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.scheduleDingdongSection') }}</span>
          <span class="rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs font-medium text-emerald-700 dark:text-emerald-300">
            {{ t('intelligenceTests.scheduleKeywordHint') }}
          </span>
        </div>
        <label class="block space-y-1">
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleDingdongPrompt') }}</span>
          <input v-model="form.dingdong_prompt" type="text" class="input w-full text-xs" />
        </label>
        <div class="space-y-1.5">
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleKeywords') }}</span>
          <div class="flex flex-wrap gap-1.5">
            <span
              v-for="(kw, idx) in form.dingdong_keywords"
              :key="kw"
              class="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 text-xs font-medium text-emerald-700 dark:text-emerald-300"
            >
              {{ kw }}
              <button
                type="button"
                class="opacity-70 hover:opacity-100"
                :aria-label="t('common.delete')"
                @click="removeKeyword(idx)"
              >
                ×
              </button>
            </span>
          </div>
          <div class="flex gap-2 pt-1">
            <input
              v-model="keywordInput"
              type="text"
              :placeholder="t('intelligenceTests.scheduleKeywordPlaceholder')"
              class="input min-w-0 flex-1 text-xs"
              @keydown.enter.prevent="addKeyword"
            />
            <button type="button" class="btn btn-secondary btn-sm shrink-0" @click="addKeyword">
              {{ t('intelligenceTests.scheduleAddKeyword') }}
            </button>
          </div>
        </div>
      </div>

      <!-- Pelican cadence -->
      <div class="space-y-2.5 rounded-xl border border-gray-200 bg-gray-50 p-3.5 dark:border-dark-600 dark:bg-dark-700/40">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-xs font-medium text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.schedulePelicanSection') }}</span>
          <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-xs font-medium text-amber-700 dark:text-amber-300">
            {{ t('intelligenceTests.schedulePelicanHint') }}
          </span>
        </div>
        <div class="grid grid-cols-3 gap-2">
          <button
            v-for="opt in pelicanOptions"
            :key="opt.value"
            type="button"
            class="rounded-lg border px-2.5 py-2 text-xs font-medium transition"
            :class="form.pelican_cadence === opt.value
              ? 'border-amber-500 bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'
              : 'border-gray-200 bg-white text-gray-600 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400'"
            @click="form.pelican_cadence = opt.value"
          >
            {{ opt.label }}
          </button>
        </div>
        <label class="block space-y-1">
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.schedulePelicanPrompt') }}</span>
          <textarea v-model="form.pelican_prompt" rows="2" class="input w-full text-xs" />
        </label>
      </div>

      <!-- Account targets -->
      <div v-if="eligibleAccounts.length" class="space-y-2">
        <p class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.scheduleAccounts') }}</p>
        <div class="flex flex-wrap gap-2">
          <label
            v-for="acc in eligibleAccounts"
            :key="acc.account_id"
            class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-gray-200 bg-white px-2.5 py-1.5 text-xs dark:border-dark-600 dark:bg-dark-800"
          >
            <input
              type="checkbox"
              :value="acc.account_id"
              v-model="form.account_ids"
              class="rounded border-gray-300 text-emerald-600 focus:ring-emerald-500"
            />
            <span class="text-gray-900 dark:text-gray-100">{{ acc.display_name }}</span>
          </label>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.scheduleAccountsHint') }}</p>
      </div>
    </form>

    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button
        type="submit"
        form="intelligence-schedule-form"
        class="btn btn-primary"
        :disabled="loading || saving"
        data-testid="schedule-save-btn"
      >
        {{ saving ? t('common.loading') : t('common.save') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import {
  DEFAULT_DINGDONG_KEYWORDS,
  DEFAULT_DINGDONG_PROMPT,
  DEFAULT_INTELLIGENCE_TEST_PROMPT,
  getIntelligenceTestSettings,
  updateIntelligenceTestSettings,
  type IntelligenceTestEffort,
  type IntelligenceTestPelicanCadence,
  type IntelligenceTestScheduleSettings,
  type IntelligenceTestTarget
} from '@/api/intelligenceTests'

const props = defineProps<{
  show: boolean
  targets: IntelligenceTestTarget[]
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'saved', settings: IntelligenceTestScheduleSettings): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const saving = ref(false)
const errorMsg = ref('')
const keywordInput = ref('')

const efforts: IntelligenceTestEffort[] = ['xhigh', 'high', 'medium', 'low', 'default']

const form = ref<IntelligenceTestScheduleSettings>({
  enabled: false,
  interval_minutes: 30,
  jitter_minutes: 5,
  model: 'gpt-6.3-astra',
  reasoning_effort: 'xhigh',
  dingdong_prompt: DEFAULT_DINGDONG_PROMPT,
  dingdong_keywords: [...DEFAULT_DINGDONG_KEYWORDS],
  pelican_cadence: 'manual',
  pelican_prompt: DEFAULT_INTELLIGENCE_TEST_PROMPT,
  account_ids: []
})

const jitterOptions = computed(() => [
  { value: 5, label: t('intelligenceTests.scheduleJitterRecommended', { minutes: 5 }) },
  { value: 10, label: t('intelligenceTests.scheduleJitterOption', { minutes: 10 }) },
  { value: 15, label: t('intelligenceTests.scheduleJitterOption', { minutes: 15 }) },
  { value: 0, label: t('intelligenceTests.scheduleJitterFixed') }
])

const pelicanOptions = computed<{ value: IntelligenceTestPelicanCadence; label: string }[]>(() => [
  { value: '6h', label: t('intelligenceTests.schedulePelican6h') },
  { value: '12h', label: t('intelligenceTests.schedulePelican12h') },
  { value: 'manual', label: t('intelligenceTests.schedulePelicanManual') }
])

const eligibleAccounts = computed(() =>
  props.targets.filter((target) => typeof target.account_id === 'number' && target.account_id > 0 && target.eligible === true)
)

function formatIntervalOption(mins: number): string {
  const label = mins >= 60
    ? t('intelligenceTests.intervalHours', { hours: mins / 60 })
    : t('intelligenceTests.intervalMinutes', { minutes: mins })
  return t('intelligenceTests.scheduleIntervalOption', { label })
}

function addKeyword() {
  const value = keywordInput.value.trim()
  if (!value) return
  if (!form.value.dingdong_keywords.some((kw) => kw.toLowerCase() === value.toLowerCase())) {
    form.value.dingdong_keywords.push(value)
  }
  keywordInput.value = ''
}

function removeKeyword(idx: number) {
  if (form.value.dingdong_keywords.length <= 1) {
    errorMsg.value = t('intelligenceTests.scheduleKeywordRequired')
    return
  }
  form.value.dingdong_keywords.splice(idx, 1)
}

function errorMessage(error: unknown, fallback: string): string {
  return error && typeof error === 'object' && 'message' in error && typeof error.message === 'string'
    ? error.message
    : fallback
}

async function loadSettings() {
  loading.value = true
  errorMsg.value = ''
  try {
    const data = await getIntelligenceTestSettings()
    const eligibleIds = new Set(eligibleAccounts.value.map((acc) => acc.account_id))
    const rawAccountIds = [...(data.account_ids ?? [])]
    form.value = {
      ...data,
      dingdong_keywords: [...(data.dingdong_keywords?.length ? data.dingdong_keywords : DEFAULT_DINGDONG_KEYWORDS)],
      account_ids: eligibleIds.size > 0 ? rawAccountIds.filter((id) => eligibleIds.has(id)) : rawAccountIds
    }
  } catch (error) {
    errorMsg.value = errorMessage(error, t('intelligenceTests.scheduleLoadFailed'))
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!form.value.dingdong_keywords.length) {
    errorMsg.value = t('intelligenceTests.scheduleKeywordRequired')
    return
  }
  saving.value = true
  errorMsg.value = ''
  try {
    const saved = await updateIntelligenceTestSettings({
      ...form.value,
      model: form.value.model.trim() || 'gpt-6.3-astra',
      dingdong_prompt: form.value.dingdong_prompt.trim() || DEFAULT_DINGDONG_PROMPT,
      pelican_prompt: form.value.pelican_prompt.trim() || DEFAULT_INTELLIGENCE_TEST_PROMPT
    })
    appStore.showSuccess(t('intelligenceTests.scheduleSaved'))
    emit('saved', saved)
    emit('close')
  } catch (error) {
    errorMsg.value = errorMessage(error, t('intelligenceTests.scheduleSaveFailed'))
  } finally {
    saving.value = false
  }
}

watch(
  () => props.show,
  (open) => {
    if (open) {
      keywordInput.value = ''
      void loadSettings()
    }
  }
)
</script>
