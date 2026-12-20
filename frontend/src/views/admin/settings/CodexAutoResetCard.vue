<template>
  <div class="card" data-testid="codex-auto-reset-card">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <div class="flex items-center gap-2">
        <Icon name="bolt" size="md" class="text-primary-500" />
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('admin.settings.codexAutoReset.title') }}
        </h2>
      </div>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('admin.settings.codexAutoReset.description') }}
      </p>
    </div>

    <div class="space-y-5 p-6">
      <div v-if="loading" class="flex items-center gap-2 text-gray-500">
        <div class="h-4 w-4 animate-spin rounded-full border-b-2 border-primary-600"></div>
        {{ t('common.loading') }}
      </div>

      <template v-else>
        <div
          class="rounded-lg border border-sky-200 bg-sky-50 p-4 dark:border-sky-800 dark:bg-sky-900/20"
        >
          <div class="flex items-start">
            <Icon name="infoCircle" size="md" class="mt-0.5 flex-shrink-0 text-sky-500" />
            <p class="ml-3 text-sm text-sky-700 dark:text-sky-300">
              {{ t('admin.settings.codexAutoReset.hint') }}
            </p>
          </div>
        </div>

        <div class="flex items-center justify-between">
          <div>
            <label class="font-medium text-gray-900 dark:text-white">
              {{ t('admin.settings.codexAutoReset.enabled') }}
            </label>
            <p class="text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.codexAutoReset.enabledHint') }}
            </p>
          </div>
          <Toggle v-model="form.enabled" data-testid="codex-auto-reset-enabled-toggle" />
        </div>

        <div class="grid grid-cols-1 gap-3 rounded-lg bg-gray-50 p-4 text-sm dark:bg-dark-700 sm:grid-cols-2">
          <div>
            <div class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.codexAutoReset.lastResetAt') }}
            </div>
            <div data-testid="codex-auto-reset-last-reset" class="mt-0.5 break-words">
              {{ formatTime(state.last_reset_at) }}
            </div>
          </div>
          <div>
            <div class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.codexAutoReset.lastCheckedAt') }}
            </div>
            <div class="mt-0.5 break-words">{{ formatTime(state.last_checked_at) }}</div>
          </div>
          <div>
            <div class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.codexAutoReset.nextCheckAt') }}
            </div>
            <div class="mt-0.5 break-words">
              {{ state.enabled ? formatTime(state.next_check_at) : t('admin.settings.codexAutoReset.disabled') }}
            </div>
          </div>
          <div v-if="summary">
            <div class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.codexAutoReset.lastResult') }}
            </div>
            <div class="mt-0.5 break-words">
              <template v-if="summary.baseline">
                {{ t('admin.settings.codexAutoReset.baselineRecorded') }}
              </template>
              <template v-else>
                {{ t('admin.settings.codexAutoReset.resultSummary', {
                  confirmed: summary.accounts_confirmed,
                  pending: summary.accounts_pending,
                  reset: summary.subscriptions_reset,
                }) }}
              </template>
            </div>
          </div>
        </div>

        <p
          v-if="state.last_error"
          role="alert"
          class="text-sm text-amber-600 dark:text-amber-400"
        >
          {{ t('admin.settings.codexAutoReset.lastError') }}: {{ state.last_error }}
        </p>

        <div class="flex flex-wrap items-center justify-end gap-2 border-t border-gray-100 pt-4 dark:border-dark-700">
          <button
            type="button"
            data-testid="codex-auto-reset-run"
            :disabled="busy || !state.enabled"
            class="btn btn-secondary btn-sm"
            @click="runNow"
          >
            {{ t('admin.settings.codexAutoReset.runNow') }}
          </button>
          <button
            type="button"
            data-testid="codex-auto-reset-save"
            :disabled="busy || form.enabled === state.enabled"
            class="btn btn-primary btn-sm"
            @click="saveSettings"
          >
            {{ busy ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { CodexAutoResetState } from '@/api/admin/codexAutoReset'
import { useAppStore } from '@/stores'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const busy = ref(false)
const state = ref<CodexAutoResetState>({
  enabled: false,
  last_reset_at: null,
  last_checked_at: null,
  next_check_at: null,
  last_error: '',
  last_summary: null,
})
const form = reactive({ enabled: false })
const summary = computed(() => state.value.last_summary ?? null)

function applyState(next: CodexAutoResetState): void {
  state.value = next
  form.enabled = next.enabled
}

function formatTime(value: string | null): string {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function errorMessage(error: unknown, fallbackKey: string): string {
  return (
    (error as { response?: { data?: { message?: string } } })?.response?.data?.message ||
    (error as { message?: string })?.message ||
    t(fallbackKey)
  )
}

async function loadSettings(): Promise<void> {
  if (typeof adminAPI.settings?.getCodexAutoResetSettings !== 'function') {
    loading.value = false
    return
  }
  loading.value = true
  try {
    applyState(await adminAPI.settings.getCodexAutoResetSettings())
  } catch (error: unknown) {
    appStore.showError(errorMessage(error, 'admin.settings.codexAutoReset.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function saveSettings(): Promise<void> {
  if (busy.value || typeof adminAPI.settings?.updateCodexAutoResetSettings !== 'function') return
  busy.value = true
  try {
    applyState(await adminAPI.settings.updateCodexAutoResetSettings(form.enabled))
    appStore.showSuccess(t('admin.settings.codexAutoReset.saved'))
  } catch (error: unknown) {
    appStore.showError(errorMessage(error, 'admin.settings.codexAutoReset.saveFailed'))
  } finally {
    busy.value = false
  }
}

async function runNow(): Promise<void> {
  if (busy.value || !state.value.enabled || typeof adminAPI.settings?.runCodexAutoResetNow !== 'function') return
  busy.value = true
  try {
    applyState(await adminAPI.settings.runCodexAutoResetNow())
    appStore.showSuccess(t('admin.settings.codexAutoReset.runTriggered'))
    window.setTimeout(() => {
      void reloadSoon()
    }, 1500)
  } catch (error: unknown) {
    appStore.showError(errorMessage(error, 'admin.settings.codexAutoReset.saveFailed'))
  } finally {
    busy.value = false
  }
}

async function reloadSoon(): Promise<void> {
  try {
    applyState(await adminAPI.settings.getCodexAutoResetSettings())
  } catch {
    // Status refresh is best-effort; the next manual refresh will retry.
  }
}

onMounted(() => {
  void loadSettings()
})
</script>
