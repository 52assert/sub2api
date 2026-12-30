<template>
  <AppLayout>
    <div class="space-y-5">
      <!-- Top header & admin controls -->
      <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
        <div class="min-w-0 space-y-1.5">
          <div class="flex flex-wrap items-center gap-2.5">
            <span
              class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium"
              :class="schedule.enabled
                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                : 'border-gray-200 bg-gray-100 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400'"
            >
              <span class="h-1.5 w-1.5 rounded-full" :class="schedule.enabled ? 'bg-emerald-500' : 'bg-gray-400'" />
              {{ cadencePillText }}
            </span>
          </div>
          <p class="text-xs text-gray-500 dark:text-gray-400 sm:text-sm">
            {{ t('intelligenceTests.retentionHint', { hours: retentionHours, count: retention }) }}
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <!-- Admin quick run dropdown -->
          <div v-if="isAdminView" ref="quickRunRef" class="relative">
            <button
              type="button"
              class="btn btn-primary btn-sm gap-1.5"
              :disabled="quickRunning || !quickRunAccountId"
              data-testid="quick-run-btn"
              @click="quickRunMenuOpen = !quickRunMenuOpen"
            >
              <Icon name="play" size="sm" />
              <span>{{ t('intelligenceTests.quickRun') }}</span>
            </button>
            <div
              v-if="quickRunMenuOpen"
              class="absolute right-0 z-40 mt-2 w-60 rounded-2xl border border-gray-200 bg-white p-1.5 shadow-xl dark:border-dark-600 dark:bg-dark-800"
            >
              <button
                type="button"
                class="flex w-full items-start gap-2.5 rounded-xl px-3 py-2.5 text-left transition hover:bg-gray-50 dark:hover:bg-dark-700"
                data-testid="quick-run-dingdong"
                @click="triggerQuickRun('dingdong')"
              >
                <span class="mt-0.5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">●</span>
                <span class="min-w-0">
                  <span class="block text-xs font-medium text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.runDingdong') }}</span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.runDingdongHint') }}</span>
                </span>
              </button>
              <button
                type="button"
                class="flex w-full items-start gap-2.5 rounded-xl px-3 py-2.5 text-left transition hover:bg-gray-50 dark:hover:bg-dark-700"
                data-testid="quick-run-pelican"
                @click="triggerQuickRun('pelican')"
              >
                <span class="mt-0.5 text-xs font-semibold text-amber-500">●</span>
                <span class="min-w-0">
                  <span class="block text-xs font-medium text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.runPelican') }}</span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.runPelicanHint') }}</span>
                </span>
              </button>
            </div>
          </div>

          <button
            v-if="isAdminView"
            type="button"
            class="btn btn-secondary btn-sm gap-1.5"
            data-testid="open-schedule-settings-btn"
            @click="settingsModalOpen = true"
          >
            <Icon name="cog" size="sm" />
            <span>{{ t('intelligenceTests.scheduleSettings') }}</span>
          </button>

          <button class="btn btn-secondary btn-sm" :disabled="refreshing" @click="refresh">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': refreshing }" />
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <!-- Subscriber scope notice -->
      <div
        v-if="!isAdminView && targets.length"
        class="rounded-2xl border border-emerald-500/25 bg-emerald-500/10 px-4 py-2.5 text-xs text-gray-800 dark:text-gray-200 sm:text-sm"
      >
        {{ targets.length === 1
          ? t('intelligenceTests.subscriberScopeSingle', { group: targets[0]!.display_name })
          : t('intelligenceTests.subscriberScopeMulti', { count: targets.length })
        }}
      </div>

      <div v-if="listError" role="alert" class="rounded-xl bg-red-50 p-4 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">
        {{ listError }}
      </div>

      <div v-if="loading" class="card p-12 text-center text-gray-500">{{ t('common.loading') }}</div>

      <div v-else-if="!targets.length && !records.length && !listError" class="card p-12 text-center">
        <Icon name="sparkles" size="xl" class="mx-auto mb-3 text-primary-500" />
        <p class="font-medium text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.empty') }}</p>
        <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">
          {{ isAdminView ? t('intelligenceTests.emptyHint') : t('intelligenceTests.emptySubscriberHint') }}
        </p>
      </div>

      <template v-else>
        <!-- Wrapped target switcher (ZERO horizontal scrollbar) -->
        <section v-if="targets.length" class="flex flex-wrap items-center gap-2" :aria-label="t('intelligenceTests.records')">
          <button
            v-if="isAdminView"
            type="button"
            class="inline-flex shrink-0 items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition sm:text-sm"
            :class="selectedTargetKey === 'all'
              ? 'border-emerald-500/50 bg-emerald-500/10 text-gray-900 shadow-sm dark:text-gray-100'
              : 'border-gray-200 bg-white text-gray-600 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400 dark:hover:text-gray-100'"
            data-testid="target-pill-all"
            @click="selectTarget('all')"
          >
            <span>{{ t('intelligenceTests.overview') }}</span>
            <span class="rounded-full bg-gray-100 px-1.5 py-0.5 text-xs tabular-nums text-gray-500 dark:bg-dark-700 dark:text-gray-400">{{ targets.length }}</span>
          </button>

          <button
            v-for="target in targets"
            :key="target.target_key"
            type="button"
            class="inline-flex shrink-0 items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition sm:text-sm"
            :class="selectedTargetKey === target.target_key
              ? 'border-emerald-500/50 bg-emerald-500/10 text-gray-900 shadow-sm dark:text-gray-100'
              : 'border-gray-200 bg-white text-gray-600 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400 dark:hover:text-gray-100'"
            :data-testid="`target-pill-${target.target_key}`"
            @click="selectTarget(target.target_key)"
          >
            <span class="h-2.5 w-2.5 rounded-full" :class="targetHealthDotClass(target.target_key)" />
            <span>{{ target.display_name }}</span>
            <span
              v-if="isAdminView && target.group_names?.length"
              class="rounded-md bg-gray-100 px-1.5 py-0.5 text-xs text-gray-500 dark:bg-dark-700 dark:text-gray-400"
            >
              {{ target.group_names[0] }}
            </span>
            <span class="text-xs font-semibold tabular-nums" :class="targetRateTextClass(target.target_key)">
              {{ targetRateLabel(target.target_key) }}
            </span>
          </button>
        </section>

        <!-- Single-target KPI cards -->
        <section v-if="selectedTarget" class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div class="card p-4">
            <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.kpiStatus') }}</p>
            <p class="mt-1.5 text-base font-semibold" :class="healthTextClass(selectedTargetHealth)">{{ healthLabel(selectedTargetHealth) }}</p>
            <p class="mt-1 truncate text-xs text-gray-500 dark:text-gray-400">{{ schedule.model }} · {{ t(`intelligenceTests.efforts.${schedule.reasoning_effort || 'default'}`) }}</p>
          </div>
          <div class="card p-4">
            <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.kpiPassRate', { hours: windowHours }) }}</p>
            <p class="mt-1.5 text-2xl font-semibold tabular-nums text-gray-900 dark:text-gray-100">
              {{ selectedTargetPassRate.rate !== null ? `${selectedTargetPassRate.rate.toFixed(1)}%` : '—' }}
            </p>
            <p class="mt-1 text-xs tabular-nums text-gray-500 dark:text-gray-400">
              {{ t('intelligenceTests.kpiPassDetail', { passed: selectedTargetPassRate.passed, total: selectedTargetPassRate.total, failed: selectedTargetPassRate.failed }) }}
            </p>
          </div>
          <div class="card p-4">
            <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.kpiCadence') }}</p>
            <p class="mt-1.5 text-base font-semibold text-gray-900 dark:text-gray-100">{{ cadenceShortText }}</p>
            <p class="mt-1 text-xs tabular-nums text-gray-500 dark:text-gray-400">{{ nextRunCountdownText }}</p>
          </div>
          <div class="card p-4">
            <div class="flex items-start justify-between gap-2">
              <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.kpiLatestPelican') }}</p>
              <button
                v-if="latestPelican"
                type="button"
                class="shrink-0 rounded-lg border border-gray-200 bg-gray-50 px-2 py-0.5 text-xs font-medium text-gray-700 transition hover:border-emerald-500 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200"
                @click="selectRecord(latestPelican.id)"
              >
                {{ t('intelligenceTests.kpiViewPelican') }}
              </button>
            </div>
            <p class="mt-1.5 text-base font-semibold" :class="latestPelicanVerdictClass">{{ latestPelicanVerdictText }}</p>
            <p class="mt-1 text-xs tabular-nums text-gray-500 dark:text-gray-400">
              {{ latestPelican ? formatTime(latestPelican.created_at) : t('intelligenceTests.kpiNoPelican') }}
            </p>
          </div>
        </section>

        <!-- 24h / 72h dot-matrix panel -->
        <section v-if="targets.length" class="card p-4 sm:p-5">
          <div class="flex flex-col gap-3 border-b border-gray-100 pb-4 dark:border-dark-700 lg:flex-row lg:items-center lg:justify-between">
            <div class="flex flex-wrap items-center gap-2">
              <div class="inline-flex rounded-xl border border-gray-200 bg-gray-50 p-1 dark:border-dark-600 dark:bg-dark-900">
                <button
                  type="button"
                  class="rounded-lg px-3 py-1.5 text-xs font-medium transition"
                  :class="windowHours === 24 ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-gray-100' : 'text-gray-500 hover:text-gray-900 dark:text-gray-400'"
                  @click="windowHours = 24"
                >
                  {{ t('intelligenceTests.window24h') }}
                </button>
                <button
                  type="button"
                  class="rounded-lg px-3 py-1.5 text-xs font-medium transition"
                  :class="windowHours === 72 ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-gray-100' : 'text-gray-500 hover:text-gray-900 dark:text-gray-400'"
                  @click="windowHours = 72"
                >
                  {{ t('intelligenceTests.window72h') }}
                </button>
              </div>
              <div class="inline-flex rounded-xl border border-gray-200 bg-gray-50 p-1 dark:border-dark-600 dark:bg-dark-900">
                <button
                  v-for="opt in filterOptions"
                  :key="opt.value"
                  type="button"
                  class="rounded-lg px-2.5 py-1.5 text-xs font-medium transition"
                  :class="probeFilter === opt.value ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-gray-100' : 'text-gray-500 hover:text-gray-900 dark:text-gray-400'"
                  @click="probeFilter = opt.value"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-gray-500 dark:text-gray-400">
              <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm bg-emerald-500" />{{ t('intelligenceTests.legendPass') }}</span>
              <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm bg-rose-500" />{{ t('intelligenceTests.legendFail') }}</span>
              <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm bg-sky-500" />{{ t('intelligenceTests.legendRunning') }}</span>
              <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm border border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800" />{{ t('intelligenceTests.legendEmpty') }}</span>
              <span class="inline-flex items-center gap-1.5">
                <span class="relative inline-flex h-2.5 w-2.5 rounded-sm bg-emerald-500">
                  <span class="absolute -right-0.5 -top-0.5 h-1.5 w-1.5 rounded-full bg-amber-400 ring-1 ring-white dark:ring-dark-800" />
                </span>
                {{ t('intelligenceTests.legendPelican') }}
              </span>
            </div>
          </div>

          <div class="pt-4">
            <IntelligenceTestDotMatrix
              :targets="targets"
              :records="records"
              :selected-target-key="selectedTargetKey"
              :selected-test-id="selectedId"
              :window-hours="windowHours"
              :interval-minutes="schedule.interval_minutes"
              :probe-filter="probeFilter"
              :now-ms="nowMs"
              @select="selectRecord"
              @open-target="selectTarget"
            />
          </div>
        </section>

        <!-- Detail & proof inspector -->
        <section v-if="records.length || selected" class="card min-w-0 overflow-hidden" :aria-label="t('intelligenceTests.result')">
          <div v-if="detailLoading" class="p-12 text-center text-gray-500">{{ t('common.loading') }}</div>
          <div v-else-if="detailError" class="space-y-3 p-6">
            <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ detailError }}</p>
            <button class="btn btn-secondary btn-sm" @click="loadSelected">{{ t('common.tryAgain') }}</button>
          </div>
          <template v-else-if="selected">
            <div class="space-y-4 border-b border-gray-100 p-5 dark:border-dark-700">
              <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="rounded-full border px-2.5 py-0.5 text-xs font-medium" :class="probeBadgeClass(selected)">
                    {{ probeLabel(selected) }}
                  </span>
                  <h2 class="break-all text-base font-semibold text-gray-900 dark:text-gray-100">{{ selected.model }}</h2>
                </div>
                <span class="rounded-full px-3 py-1 text-xs font-medium" :class="selectedVerdictClass(selected)">
                  {{ selectedVerdictText(selected) }}
                </span>
              </div>

              <dl class="grid gap-x-5 gap-y-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
                <div>
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ isAdminView ? t('intelligenceTests.account') : t('intelligenceTests.group') }}</dt>
                  <dd class="mt-1 break-all text-gray-900 dark:text-gray-100" data-testid="intelligence-test-account">{{ accountName(selected) }}</dd>
                </div>
                <div>
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.runner') }}</dt>
                  <dd class="mt-1 text-gray-900 dark:text-gray-100" data-testid="intelligence-test-runner">{{ runnerLabel(selected) }}</dd>
                </div>
                <div v-if="selected.runner_version">
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.runnerVersion') }}</dt>
                  <dd class="mt-1 break-all text-gray-900 dark:text-gray-100">{{ selected.runner_version }}</dd>
                </div>
                <div v-if="selected.effective_model && selected.effective_model !== selected.model">
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.effectiveModel') }}</dt>
                  <dd class="mt-1 break-all text-gray-900 dark:text-gray-100">{{ selected.effective_model }}</dd>
                </div>
                <div v-if="selected.artifact_name">
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.artifactName') }}</dt>
                  <dd class="mt-1 break-all text-gray-900 dark:text-gray-100">{{ selected.artifact_name }}</dd>
                </div>
                <div>
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.reasoningEffort') }}</dt>
                  <dd class="mt-1 text-gray-900 dark:text-gray-100">{{ t(`intelligenceTests.efforts.${selected.reasoning_effort || 'default'}`) }}</dd>
                </div>
                <div>
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.duration') }}</dt>
                  <dd class="mt-1 tabular-nums text-gray-900 dark:text-gray-100">{{ selected.duration_ms > 0 ? formatDuration(selected.duration_ms) : '—' }}</dd>
                </div>
                <div>
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.triggerLabel') }}</dt>
                  <dd class="mt-1 text-gray-900 dark:text-gray-100">
                    {{ selected.trigger_source === 'auto' ? t('intelligenceTests.triggerAuto') : t('intelligenceTests.triggerManual') }}
                  </dd>
                </div>
                <div>
                  <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.createdAt') }}</dt>
                  <dd class="mt-1 tabular-nums text-gray-900 dark:text-gray-100">
                    {{ formatTime(selected.created_at) }}
                    <span v-if="selectedJitterNote" class="mt-0.5 block text-xs text-gray-500 dark:text-gray-400">{{ selectedJitterNote }}</span>
                  </dd>
                </div>
              </dl>

              <!-- Verdict explanation + admin override controls -->
              <div
                v-if="!isIntelligenceTestActive(selected)"
                class="flex flex-col gap-3 rounded-xl border p-3.5 sm:flex-row sm:items-center sm:justify-between"
                :class="verdictBannerClass(selected)"
              >
                <div class="text-xs sm:text-sm">
                  <span class="font-semibold">{{ selectedVerdictText(selected) }}</span>
                  <span v-if="selected.verdict_reason" class="ml-1.5">{{ selected.verdict_reason }}</span>
                </div>
                <div v-if="isAdminView" class="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    class="rounded-lg border px-3 py-1.5 text-xs font-medium transition"
                    :class="resolveEffectiveVerdict(selected) === 'pass'
                      ? 'border-emerald-500 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                      : 'border-gray-200 bg-white text-gray-700 hover:border-emerald-500 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200'"
                    :disabled="verdictUpdating"
                    data-testid="override-verdict-pass"
                    @click="setVerdict('pass')"
                  >
                    {{ t('intelligenceTests.markPass') }}
                  </button>
                  <button
                    type="button"
                    class="rounded-lg border px-3 py-1.5 text-xs font-medium transition"
                    :class="resolveEffectiveVerdict(selected) === 'fail'
                      ? 'border-rose-500 bg-rose-500/15 text-rose-700 dark:text-rose-300'
                      : 'border-gray-200 bg-white text-gray-700 hover:border-rose-500 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200'"
                    :disabled="verdictUpdating"
                    data-testid="override-verdict-fail"
                    @click="setVerdict('fail')"
                  >
                    {{ t('intelligenceTests.markFail') }}
                  </button>
                </div>
              </div>

              <details>
                <summary class="cursor-pointer text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.prompt') }}</summary>
                <p class="mt-2 whitespace-pre-wrap break-words rounded-lg bg-gray-50 p-3 text-sm text-gray-700 dark:bg-dark-900 dark:text-gray-300">{{ selected.prompt }}</p>
              </details>
              <details v-if="selected.final_message && selected.final_message !== selected.output" data-testid="intelligence-test-final-message">
                <summary class="cursor-pointer text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('intelligenceTests.finalMessage') }}</summary>
                <p class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-gray-50 p-3 text-sm text-gray-700 dark:bg-dark-900 dark:text-gray-300">{{ selected.final_message }}</p>
              </details>
            </div>

            <div v-if="isIntelligenceTestActive(selected)" class="flex items-center gap-3 p-8 text-sm text-gray-500 dark:text-gray-400" data-testid="intelligence-test-active">
              <Icon name="refresh" size="md" class="shrink-0 animate-spin text-primary-500" />
              <p>{{ t('intelligenceTests.runningHint') }}</p>
            </div>
            <div v-else-if="selected.status === 'failed'" class="space-y-2 p-5">
              <p class="font-medium text-red-600 dark:text-red-400">{{ t('intelligenceTests.failed') }}</p>
              <p role="alert" class="whitespace-pre-wrap break-words text-sm text-red-600 dark:text-red-400">{{ selected.error || t('intelligenceTests.unknownError') }}</p>
            </div>
            <div v-if="selected.output" class="space-y-4 p-5">
              <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex gap-2" role="group" :aria-label="t('intelligenceTests.result')">
                  <button
                    class="btn btn-sm"
                    :class="tab === 'preview' ? 'btn-primary' : 'btn-secondary'"
                    :aria-pressed="tab === 'preview'"
                    data-testid="intelligence-test-preview-tab"
                    @click="tab = 'preview'"
                  >
                    {{ t('intelligenceTests.preview') }}
                  </button>
                  <button
                    class="btn btn-sm"
                    :class="tab === 'source' ? 'btn-primary' : 'btn-secondary'"
                    :aria-pressed="tab === 'source'"
                    data-testid="intelligence-test-source-tab"
                    @click="tab = 'source'"
                  >
                    {{ t('intelligenceTests.source') }}
                  </button>
                </div>
                <button class="btn btn-secondary btn-sm" @click="copyOutput">{{ t('intelligenceTests.copyOutput') }}</button>
              </div>
              <iframe
                v-if="tab === 'preview' && preview"
                :key="selected.id"
                :srcdoc="preview"
                sandbox="allow-scripts"
                referrerpolicy="no-referrer"
                :title="t('intelligenceTests.previewTitle')"
                class="h-[65vh] min-h-[400px] w-full rounded-xl border border-gray-200 bg-white dark:border-dark-600"
                data-testid="intelligence-test-preview"
              />
              <div
                v-else-if="tab === 'preview'"
                class="markdown-body intelligence-test-markdown max-h-[70vh] overflow-auto break-words rounded-xl bg-gray-50 p-4 dark:bg-dark-900"
                data-testid="intelligence-test-markdown"
                v-html="markdown"
              />
              <pre v-else class="max-h-[70vh] overflow-auto whitespace-pre-wrap break-words rounded-xl bg-gray-950 p-4 text-xs text-gray-100" data-testid="intelligence-test-source"><code>{{ selected.output }}</code></pre>
            </div>
            <p v-else-if="selected.status === 'succeeded'" class="p-5 text-sm text-gray-500">{{ t('intelligenceTests.noOutput') }}</p>
          </template>
        </section>

        <!-- Recent Pelican visual samples strip -->
        <section v-if="selectedTarget && recentPelicans.length" class="card p-4 sm:p-5">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 class="text-sm font-semibold text-gray-900 dark:text-gray-100">{{ t('intelligenceTests.pelicanStripTitle') }}</h3>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.pelicanStripSubtitle') }}</p>
            </div>
            <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTests.pelicanStripCount', { count: recentPelicans.length }) }}</span>
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <button
              v-for="item in recentPelicans"
              :key="item.id"
              type="button"
              class="flex items-center justify-between gap-3 rounded-xl border p-3.5 text-left transition"
              :class="selectedId === item.id
                ? 'border-emerald-500 bg-emerald-50/40 ring-1 ring-emerald-500/30 dark:bg-emerald-900/10'
                : 'border-gray-200 bg-gray-50 hover:border-emerald-400 dark:border-dark-600 dark:bg-dark-900/40'"
              @click="selectRecord(item.id)"
            >
              <div class="min-w-0">
                <p class="text-xs font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ formatTime(item.created_at) }}</p>
                <p class="mt-1 truncate text-xs text-gray-500 dark:text-gray-400">
                  {{ item.svg_node_count ? t('intelligenceTests.pelicanNodes', { count: item.svg_node_count }) : item.output_preview || t('intelligenceTests.probeShortPelican') }}
                  <span v-if="item.duration_ms > 0"> · {{ formatDuration(item.duration_ms) }}</span>
                </p>
              </div>
              <span class="shrink-0 rounded-full px-2 py-0.5 text-xs font-medium" :class="selectedVerdictClass(item)">
                {{ selectedVerdictText(item) }}
              </span>
            </button>
          </div>
        </section>
      </template>
    </div>

    <IntelligenceTestSettingsModal
      v-if="isAdminView"
      :show="settingsModalOpen"
      :targets="targets"
      @close="settingsModalOpen = false"
      @saved="onSettingsSaved"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import IntelligenceTestDotMatrix from '@/components/intelligence/IntelligenceTestDotMatrix.vue'
import IntelligenceTestSettingsModal from '@/components/intelligence/IntelligenceTestSettingsModal.vue'
import {
  DEFAULT_DINGDONG_PROMPT,
  DEFAULT_INTELLIGENCE_TEST_PROMPT,
  createIntelligenceTest,
  getIntelligenceTest,
  isIntelligenceTestActive,
  listIntelligenceTests,
  resolveProbeType,
  updateIntelligenceTestVerdict,
  type IntelligenceTestRecord,
  type IntelligenceTestScheduleSettings,
  type IntelligenceTestScheduleSummary,
  type IntelligenceTestTarget
} from '@/api/intelligenceTests'
import {
  classifyTargetHealth,
  computeJitterOffsetMinutes,
  computePassRate,
  resolveEffectiveVerdict,
  type IntelligenceMatrixFilter,
  type IntelligenceTargetHealth
} from '@/utils/intelligenceTestMatrix'
import { buildIntelligenceTestPreview } from '@/utils/intelligenceTestPreview'
import { renderIntelligenceTestMarkdown } from '@/utils/intelligenceTestMarkdown'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import '@/styles/announcement-markdown.css'
import 'katex/dist/katex.min.css'

const { t, locale } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

const records = ref<IntelligenceTestRecord[]>([])
const targets = ref<IntelligenceTestTarget[]>([])
const serverIsAdmin = ref<boolean | null>(null)
const selectedTargetKey = ref('all')
const selectedId = ref<number | null>(null)
const selected = ref<IntelligenceTestRecord | null>(null)
const retention = ref(250)
const retentionHours = ref(72)
const windowHours = ref<24 | 72>(24)
const probeFilter = ref<IntelligenceMatrixFilter>('all')
const schedule = ref<IntelligenceTestScheduleSummary>({
  enabled: false,
  interval_minutes: 30,
  jitter_minutes: 5,
  pelican_cadence: 'manual',
  model: 'gpt-6.3-astra',
  reasoning_effort: 'xhigh'
})

const loading = ref(true)
const refreshing = ref(false)
const detailLoading = ref(false)
const quickRunning = ref(false)
const quickRunMenuOpen = ref(false)
const quickRunRef = ref<HTMLElement | null>(null)
const settingsModalOpen = ref(false)
const verdictUpdating = ref(false)
const listError = ref('')
const detailError = ref('')
const tab = ref<'preview' | 'source'>('preview')
const nowMs = ref(Date.now())

const preview = computed(() => (selected.value?.output ? buildIntelligenceTestPreview(selected.value.output) : null))
const markdown = computed(() => (selected.value?.output && !preview.value ? renderIntelligenceTestMarkdown(selected.value.output) : ''))
const isAdminView = computed(() => serverIsAdmin.value ?? authStore.isAdmin)

const filterOptions = computed<{ value: IntelligenceMatrixFilter; label: string }[]>(() => [
  { value: 'all', label: t('intelligenceTests.filterAll') },
  { value: 'dingdong', label: t('intelligenceTests.filterDingdong') },
  { value: 'pelican', label: t('intelligenceTests.filterPelican') }
])

const selectedTarget = computed(() =>
  selectedTargetKey.value === 'all'
    ? null
    : targets.value.find((item) => item.target_key === selectedTargetKey.value) ?? null
)

const selectedTargetRecords = computed(() =>
  selectedTarget.value ? records.value.filter((rec) => rec.target_key === selectedTarget.value!.target_key) : []
)

const selectedTargetHealth = computed(() => classifyTargetHealth(selectedTargetRecords.value, nowMs.value))
const selectedTargetPassRate = computed(() => computePassRate(selectedTargetRecords.value, windowHours.value, nowMs.value))

const recentPelicans = computed(() =>
  selectedTargetRecords.value
    .filter((rec) => resolveProbeType(rec) === 'pelican')
    .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
    .slice(0, 6)
)

const latestPelican = computed(() => recentPelicans.value[0] ?? null)

const latestPelicanVerdictText = computed(() => {
  if (!latestPelican.value) return t('intelligenceTests.kpiNoPelican')
  return selectedVerdictText(latestPelican.value)
})

const latestPelicanVerdictClass = computed(() => {
  if (!latestPelican.value) return 'text-gray-500 dark:text-gray-400'
  if (isIntelligenceTestActive(latestPelican.value)) return 'text-sky-600 dark:text-sky-400'
  return resolveEffectiveVerdict(latestPelican.value) === 'pass'
    ? 'text-emerald-600 dark:text-emerald-400'
    : 'text-rose-600 dark:text-rose-400'
})

const quickRunAccountId = computed<number | null>(() => {
  if (selectedTarget.value?.account_id) return selectedTarget.value.account_id
  const firstEligible = targets.value.find((item) => typeof item.account_id === 'number' && item.account_id > 0 && item.eligible !== false)
  return firstEligible?.account_id ?? targets.value.find((item) => typeof item.account_id === 'number' && item.account_id > 0)?.account_id ?? null
})

function formatIntervalLabel(mins: number): string {
  return mins >= 60
    ? t('intelligenceTests.intervalHours', { hours: mins / 60 })
    : t('intelligenceTests.intervalMinutes', { minutes: mins })
}

const cadencePillText = computed(() => {
  if (!schedule.value.enabled) return t('intelligenceTests.cadencePaused')
  const jitter = schedule.value.jitter_minutes > 0
    ? t('intelligenceTests.jitterLabel', { minutes: schedule.value.jitter_minutes })
    : t('intelligenceTests.jitterFixed')
  return t('intelligenceTests.cadenceActive', {
    interval: formatIntervalLabel(schedule.value.interval_minutes),
    jitter
  })
})

const cadenceShortText = computed(() => {
  if (!schedule.value.enabled) return t('intelligenceTests.cadencePaused')
  const interval = formatIntervalLabel(schedule.value.interval_minutes)
  if (schedule.value.jitter_minutes > 0) {
    return `${interval}（±${schedule.value.jitter_minutes}m）`
  }
  return interval
})

const nextRunCountdownText = computed(() => {
  if (!schedule.value.enabled || !selectedTarget.value?.next_run_at) {
    return t('intelligenceTests.kpiNextRunManual')
  }
  const targetMs = Date.parse(selectedTarget.value.next_run_at)
  if (Number.isNaN(targetMs)) return t('intelligenceTests.kpiNextRunManual')
  const remainingSec = Math.max(0, Math.floor((targetMs - nowMs.value) / 1000))
  const mins = String(Math.floor(remainingSec / 60)).padStart(2, '0')
  const secs = String(remainingSec % 60).padStart(2, '0')
  return t('intelligenceTests.kpiNextRun', { countdown: `${mins}:${secs}` })
})

const selectedJitterNote = computed(() => {
  if (!selected.value) return ''
  const offset = computeJitterOffsetMinutes(selected.value)
  if (offset === null || !selected.value.scheduled_at) return ''
  const sched = new Date(selected.value.scheduled_at)
  const hhmm = `${String(sched.getHours()).padStart(2, '0')}:${String(sched.getMinutes()).padStart(2, '0')}`
  return t('intelligenceTests.scheduledAtNote', {
    time: hhmm,
    offset: offset > 0 ? `+${offset}` : `${offset}`
  })
})

let timer: ReturnType<typeof setTimeout> | undefined
let clockTimer: ReturnType<typeof setInterval> | undefined
let destroyed = false
let detailRequest = 0
let listController: AbortController | undefined
let detailController: AbortController | undefined

function errorMessage(error: unknown, fallback: string): string {
  return error && typeof error === 'object' && 'message' in error && typeof error.message === 'string' ? error.message : fallback
}

function formatTime(value?: string): string {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(locale.value)
}

function formatDuration(milliseconds: number): string {
  const sec = milliseconds / 1000
  if (sec >= 60) {
    return t('intelligenceTests.durationMinutesSeconds', {
      minutes: Math.floor(sec / 60),
      seconds: Math.round(sec % 60)
    })
  }
  return t('intelligenceTests.durationSeconds', { seconds: sec.toFixed(1) })
}

function accountName(record: IntelligenceTestRecord): string {
  return record.display_name?.trim() || record.account_name?.trim() || t('intelligenceTests.unknownAccount')
}

function runnerLabel(record: IntelligenceTestRecord): string {
  return t(`intelligenceTests.runners.${record.runner === 'codex_cli' ? 'codex_cli' : 'http'}`)
}

function probeLabel(record: IntelligenceTestRecord): string {
  const type = resolveProbeType(record)
  if (type === 'dingdong') return t('intelligenceTests.probeDingdong')
  if (type === 'pelican') return t('intelligenceTests.probePelican')
  return t('intelligenceTests.probeCustom')
}

function probeBadgeClass(record: IntelligenceTestRecord): string {
  const type = resolveProbeType(record)
  if (type === 'pelican') return 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'
  if (type === 'dingdong') return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
  return 'border-gray-200 bg-gray-100 text-gray-600 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300'
}

function healthLabel(health: IntelligenceTargetHealth): string {
  if (health === 'degraded') return t('intelligenceTests.healthDegraded')
  if (health === 'watch') return t('intelligenceTests.healthWatch')
  if (health === 'healthy') return t('intelligenceTests.healthHealthy')
  return t('intelligenceTests.healthEmpty')
}

function healthTextClass(health: IntelligenceTargetHealth): string {
  if (health === 'degraded') return 'text-rose-600 dark:text-rose-400'
  if (health === 'watch') return 'text-amber-600 dark:text-amber-400'
  if (health === 'healthy') return 'text-emerald-600 dark:text-emerald-400'
  return 'text-gray-500 dark:text-gray-400'
}

function targetRecordsByKey(key: string): IntelligenceTestRecord[] {
  return records.value.filter((rec) => rec.target_key === key)
}

function targetHealthDotClass(key: string): string {
  const health = classifyTargetHealth(targetRecordsByKey(key), nowMs.value)
  if (health === 'degraded') return 'bg-rose-500'
  if (health === 'watch') return 'bg-amber-500'
  if (health === 'healthy') return 'bg-emerald-500'
  return 'bg-gray-300 dark:bg-dark-500'
}

function targetRateLabel(key: string): string {
  const stats = computePassRate(targetRecordsByKey(key), windowHours.value, nowMs.value)
  return stats.rate !== null ? `${stats.rate.toFixed(1)}%` : '—'
}

function targetRateTextClass(key: string): string {
  const health = classifyTargetHealth(targetRecordsByKey(key), nowMs.value)
  return health === 'degraded' ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-600 dark:text-emerald-400'
}

function selectedVerdictText(record: IntelligenceTestRecord): string {
  if (isIntelligenceTestActive(record)) return t(`intelligenceTests.statuses.${record.status}`)
  const verdict = resolveEffectiveVerdict(record)
  const suffix = record.manual_override ? t('intelligenceTests.verdictManualTag') : ''
  if (verdict === 'pass') return `${t('intelligenceTests.verdictPass')}${suffix}`
  if (verdict === 'fail') return `${t('intelligenceTests.verdictFail')}${suffix}`
  return t('intelligenceTests.verdictUnknown')
}

function selectedVerdictClass(record: IntelligenceTestRecord): string {
  if (isIntelligenceTestActive(record)) {
    return record.status === 'running'
      ? 'bg-sky-100 text-sky-700 dark:bg-sky-900/30 dark:text-sky-300'
      : 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
  }
  const verdict = resolveEffectiveVerdict(record)
  if (verdict === 'pass') return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
  if (verdict === 'fail') return 'bg-rose-100 text-rose-700 dark:bg-rose-900/30 dark:text-rose-300'
  return 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
}

function verdictBannerClass(record: IntelligenceTestRecord): string {
  const verdict = resolveEffectiveVerdict(record)
  if (verdict === 'pass') return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-900 dark:text-emerald-200'
  if (verdict === 'fail') return 'border-rose-500/30 bg-rose-500/10 text-rose-900 dark:text-rose-200'
  return 'border-amber-500/30 bg-amber-500/10 text-amber-900 dark:text-amber-200'
}

function deriveFallbackTargets(items: IntelligenceTestRecord[]): IntelligenceTestTarget[] {
  const seen = new Map<string, IntelligenceTestTarget>()
  for (const item of items) {
    const key = item.target_key || `name:${item.display_name || item.account_name || 'unknown'}`
    if (!item.target_key) item.target_key = key
    if (!seen.has(key)) {
      seen.set(key, {
        target_key: key,
        display_name: item.display_name || item.account_name || t('intelligenceTests.unknownAccount'),
        group_names: item.group_names,
        platform: item.platform
      })
    }
  }
  return Array.from(seen.values())
}

function selectTarget(key: string) {
  selectedTargetKey.value = key
  if (key !== 'all') {
    const newest = records.value.find((rec) => rec.target_key === key)
    if (newest) void selectRecord(newest.id)
  }
}

async function loadSelected() {
  if (selectedId.value === null) return
  const id = selectedId.value
  const request = ++detailRequest
  detailController?.abort()
  detailController = new AbortController()
  detailLoading.value = selected.value?.id !== id
  detailError.value = ''
  try {
    const record = await getIntelligenceTest(id, { signal: detailController.signal })
    if (destroyed || request !== detailRequest) return
    selected.value = record
  } catch (error) {
    if (!destroyed && request === detailRequest) detailError.value = errorMessage(error, t('intelligenceTests.loadDetailFailed'))
  } finally {
    if (request === detailRequest) detailLoading.value = false
  }
}

async function selectRecord(id: number) {
  selectedId.value = id
  tab.value = 'preview'
  await loadSelected()
}

async function triggerQuickRun(probeType: 'dingdong' | 'pelican') {
  quickRunMenuOpen.value = false
  const accountId = quickRunAccountId.value
  if (!accountId) {
    appStore.showError(t('intelligenceTests.noEligibleAccount'))
    return
  }
  quickRunning.value = true
  try {
    const created = await createIntelligenceTest(accountId, {
      model: schedule.value.model || 'gpt-6.3-astra',
      runner: 'codex_cli',
      reasoning_effort: schedule.value.reasoning_effort || 'xhigh',
      prompt: probeType === 'dingdong' ? DEFAULT_DINGDONG_PROMPT : DEFAULT_INTELLIGENCE_TEST_PROMPT,
      probe_type: probeType
    })
    appStore.showSuccess(t('intelligenceTests.submitted'), 5000)
    selectedId.value = created.id
    await refresh()
  } catch (error) {
    appStore.showError(errorMessage(error, t('intelligenceTests.submitFailed')))
  } finally {
    quickRunning.value = false
  }
}

async function setVerdict(verdict: 'pass' | 'fail') {
  if (!selected.value || verdictUpdating.value) return
  verdictUpdating.value = true
  try {
    const updated = await updateIntelligenceTestVerdict(selected.value.id, verdict)
    selected.value = { ...selected.value, ...updated }
    records.value = records.value.map((rec) =>
      rec.id === updated.id ? { ...rec, verdict: updated.verdict, manual_override: updated.manual_override } : rec
    )
    appStore.showSuccess(t('intelligenceTests.verdictUpdated'))
  } catch (error) {
    appStore.showError(errorMessage(error, t('intelligenceTests.verdictUpdateFailed')))
  } finally {
    verdictUpdating.value = false
  }
}

function onSettingsSaved(saved: IntelligenceTestScheduleSettings) {
  schedule.value = {
    enabled: saved.enabled,
    interval_minutes: saved.interval_minutes,
    jitter_minutes: saved.jitter_minutes,
    pelican_cadence: saved.pelican_cadence,
    model: saved.model,
    reasoning_effort: saved.reasoning_effort
  }
  void refresh()
}

function scheduleRefresh() {
  clearTimeout(timer)
  if (!destroyed && records.value.some(isIntelligenceTestActive)) {
    timer = setTimeout(() => {
      void refresh()
    }, 5000)
  }
}

async function refresh() {
  if (refreshing.value || destroyed) return
  refreshing.value = true
  listController = new AbortController()
  try {
    const response = await listIntelligenceTests({ signal: listController.signal })
    if (destroyed) return
    nowMs.value = Date.now()
    if (typeof response.is_admin === 'boolean') serverIsAdmin.value = response.is_admin
    records.value = response.items
    retention.value = response.retention
    retentionHours.value = response.retention_hours || 72
    if (response.schedule) schedule.value = response.schedule
    targets.value = response.targets?.length ? response.targets : deriveFallbackTargets(response.items)
    listError.value = ''

    const admin = serverIsAdmin.value ?? authStore.isAdmin
    if (!targets.value.length) {
      selectedTargetKey.value = admin ? 'all' : ''
    } else if (!admin && (selectedTargetKey.value === 'all' || !targets.value.some((item) => item.target_key === selectedTargetKey.value))) {
      selectedTargetKey.value = targets.value[0]!.target_key
    } else if (admin && selectedTargetKey.value !== 'all' && !targets.value.some((item) => item.target_key === selectedTargetKey.value)) {
      selectedTargetKey.value = 'all'
    }

    if (!records.value.length) {
      ++detailRequest
      detailController?.abort()
      selectedId.value = null
      selected.value = null
    } else if (!records.value.some((record) => record.id === selectedId.value)) {
      const requestedId = Number(route.query.test)
      const pick = records.value.find((record) => record.id === requestedId)?.id ?? records.value[0]!.id
      await selectRecord(pick)
    } else {
      const current = records.value.find((record) => record.id === selectedId.value)
      if (!selected.value || isIntelligenceTestActive(selected.value) || current?.status !== selected.value.status || current?.verdict !== selected.value.verdict) {
        await loadSelected()
      }
    }
  } catch (error) {
    if (!destroyed) listError.value = errorMessage(error, t('intelligenceTests.loadFailed'))
  } finally {
    loading.value = false
    refreshing.value = false
    scheduleRefresh()
  }
}

async function copyOutput() {
  if (!selected.value?.output) return
  await copyToClipboard(selected.value.output, t('intelligenceTests.copied'))
}

function onVisibilityChange() {
  if (!document.hidden) void refresh()
}

function onDocumentClick(event: MouseEvent) {
  if (quickRunRef.value && !quickRunRef.value.contains(event.target as Node)) {
    quickRunMenuOpen.value = false
  }
}

onMounted(() => {
  void refresh()
  clockTimer = setInterval(() => {
    nowMs.value = Date.now()
  }, 1000)
  document.addEventListener('visibilitychange', onVisibilityChange)
  document.addEventListener('click', onDocumentClick)
})

onBeforeUnmount(() => {
  destroyed = true
  ++detailRequest
  clearTimeout(timer)
  clearInterval(clockTimer)
  listController?.abort()
  detailController?.abort()
  document.removeEventListener('visibilitychange', onVisibilityChange)
  document.removeEventListener('click', onDocumentClick)
})
</script>

<style scoped>
.intelligence-test-markdown :deep(.katex-display) {
  max-width: 100%;
  overflow-x: auto;
  overflow-y: hidden;
}
</style>
