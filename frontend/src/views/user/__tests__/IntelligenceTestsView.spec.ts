import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import IntelligenceTestsView from '../IntelligenceTestsView.vue'
import type { IntelligenceTestRecord } from '@/api/intelligenceTests'

const {
  listIntelligenceTests,
  getIntelligenceTest,
  createIntelligenceTest,
  updateIntelligenceTestVerdict,
  copyToClipboard,
  showSuccess,
  showError,
  query,
  mockAuthState
} = vi.hoisted(() => ({
  listIntelligenceTests: vi.fn(),
  getIntelligenceTest: vi.fn(),
  createIntelligenceTest: vi.fn(),
  updateIntelligenceTestVerdict: vi.fn(),
  copyToClipboard: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
  query: {} as Record<string, string>,
  mockAuthState: { isAdmin: false }
}))

vi.mock('@/api/intelligenceTests', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/api/intelligenceTests')>(),
  listIntelligenceTests,
  getIntelligenceTest,
  createIntelligenceTest,
  updateIntelligenceTestVerdict
}))
vi.mock('vue-router', () => ({ useRoute: () => ({ query }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess, showError }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => mockAuthState }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: ref('en') })
}))

const NOW = new Date('2026-12-30T14:00:00Z')

function recentIso(minutesAgo: number): string {
  return new Date(NOW.getTime() - minutesAgo * 60 * 1000).toISOString()
}

function record(overrides: Partial<IntelligenceTestRecord> = {}): IntelligenceTestRecord {
  return {
    id: 1,
    account_name: 'Test account',
    display_name: 'Test account',
    target_key: 'account:1',
    platform: 'openai',
    model: 'gpt-test',
    runner: 'http',
    runner_version: '',
    effective_model: '',
    artifact_name: '',
    final_message: '',
    reasoning_effort: 'high',
    prompt: 'Animate a cycling pelican',
    status: 'running',
    created_at: recentIso(5),
    duration_ms: 0,
    probe_type: 'pelican',
    trigger_source: 'manual',
    verdict: 'unknown',
    ...overrides
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolver) => { resolve = resolver })
  return { promise, resolve }
}

function mountView() {
  return mount(IntelligenceTestsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true,
        IntelligenceTestSettingsModal: true
      }
    }
  })
}

describe('IntelligenceTestsView', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(NOW)
    mockAuthState.isAdmin = false
    listIntelligenceTests.mockReset().mockResolvedValue({
      is_admin: false,
      items: [record()],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockReset().mockResolvedValue(record())
    createIntelligenceTest.mockReset().mockResolvedValue(record({ id: 99, status: 'queued' }))
    updateIntelligenceTestVerdict.mockReset().mockImplementation(async (id: number, verdict: 'pass' | 'fail') =>
      record({ id, status: 'succeeded', verdict, manual_override: true })
    )
    copyToClipboard.mockReset().mockResolvedValue(true)
    showSuccess.mockReset()
    showError.mockReset()
    for (const key of Object.keys(query)) delete query[key]
  })
  afterEach(() => { vi.useRealTimers() })

  it('polls background jobs through completion and renders the final artifact in an isolated iframe', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-testid="intelligence-test-active"]').exists()).toBe(true)
    const finished = record({
      status: 'succeeded',
      verdict: 'pass',
      duration_ms: 12345,
      output: '<html><body><svg><circle /></svg><script>animate()</script></body></html>'
    })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [finished],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(finished)
    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(listIntelligenceTests).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="intelligence-test-active"]').exists()).toBe(false)
    const frame = wrapper.get('[data-testid="intelligence-test-preview"]')
    expect(frame.attributes('sandbox')).toBe('allow-scripts')
    expect(frame.attributes('referrerpolicy')).toBe('no-referrer')
    expect(frame.attributes('srcdoc')).toContain("connect-src 'none'")
    expect(frame.attributes('srcdoc')).toContain('<svg>')
    await vi.advanceTimersByTimeAsync(10000)
    expect(listIntelligenceTests).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('selects the newly submitted task from the query without any administrator APIs', async () => {
    query.test = '2'
    const first = record({ id: 1, target_key: 'group:9:1', display_name: 'GPT Pro20x Event', account_name: 'GPT Pro20x Event', created_at: recentIso(5) })
    const second = record({ id: 2, target_key: 'group:9:1', display_name: 'GPT Pro20x Event', account_name: 'GPT Pro20x Event', created_at: recentIso(45) })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [first, second],
      targets: [{ target_key: 'group:9:1', display_name: 'GPT Pro20x Event', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(second)
    const wrapper = mountView()
    await flushPromises()
    expect(getIntelligenceTest).toHaveBeenCalledWith(2, { signal: expect.any(AbortSignal) })
    expect(wrapper.get('[data-testid="intelligence-test-record-2"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="quick-run-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="open-schedule-settings-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="override-verdict-pass"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('account_id')
    wrapper.unmount()
  })

  it('shows admin controls, overview target switching, quick run, and verdict override', async () => {
    mockAuthState.isAdmin = true
    const rec1 = record({ id: 1, target_key: 'account:37', display_name: 'Pro200 Event', account_name: 'Pro200 Event', status: 'succeeded', verdict: 'fail', created_at: recentIso(10) })
    const rec2 = record({ id: 2, target_key: 'account:38', display_name: 'Pro200 ZERO', account_name: 'Pro200 ZERO', status: 'succeeded', verdict: 'pass', created_at: recentIso(15) })
    listIntelligenceTests.mockResolvedValue({
      is_admin: true,
      items: [rec1, rec2],
      targets: [
        { target_key: 'account:37', account_id: 37, display_name: 'Pro200 Event', group_names: ['GPT Pro20x Event'], platform: 'openai', eligible: true },
        { target_key: 'account:38', account_id: 38, display_name: 'Pro200 ZERO', group_names: ['GPT Pro20x Hero'], platform: 'openai', eligible: true }
      ],
      retention: 250,
      retention_hours: 72,
      schedule: { enabled: true, interval_minutes: 30, jitter_minutes: 5, pelican_cadence: 'manual', model: 'gpt-6.3-astra', reasoning_effort: 'xhigh' }
    })
    getIntelligenceTest.mockImplementation(async (id: number) => (id === 2 ? rec2 : rec1))

    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-testid="quick-run-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="open-schedule-settings-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="target-pill-all"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="intelligence-test-account"]').text()).toBe('Pro200 Event')
    expect(wrapper.text()).not.toContain('GPT Pro20x Event')
    expect(wrapper.text()).not.toContain('GPT Pro20x Hero')

    // Manual verdict override
    await wrapper.get('[data-testid="override-verdict-pass"]').trigger('click')
    await flushPromises()
    expect(updateIntelligenceTestVerdict).toHaveBeenCalledWith(1, 'pass')
    expect(showSuccess).toHaveBeenCalledWith('intelligenceTests.verdictUpdated')

    // Quick run Dingdong
    await wrapper.get('[data-testid="quick-run-btn"]').trigger('click')
    await wrapper.get('[data-testid="quick-run-dingdong"]').trigger('click')
    await flushPromises()
    expect(createIntelligenceTest).toHaveBeenCalledWith(37, expect.objectContaining({
      probe_type: 'dingdong',
      runner: 'codex_cli'
    }))

    // Switch target pill
    await wrapper.get('[data-testid="target-pill-account:38"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="intelligence-test-account"]').text()).toBe('Pro200 ZERO')
    wrapper.unmount()
  })

  it('shows masked subscribed group targets without overview pill or admin controls for non-admin users', async () => {
    mockAuthState.isAdmin = false
    const rec1 = record({ id: 1, target_key: 'group:9:1', display_name: 'GPT Pro20x Event', account_name: 'GPT Pro20x Event', status: 'succeeded', verdict: 'pass', created_at: recentIso(10) })
    const rec2 = record({ id: 2, target_key: 'group:10:1', display_name: 'Team Pool', account_name: 'Team Pool', status: 'succeeded', verdict: 'pass', created_at: recentIso(15) })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [rec1, rec2],
      targets: [
        { target_key: 'group:9:1', display_name: 'GPT Pro20x Event', group_names: ['GPT Pro20x Event'], platform: 'openai', eligible: true },
        { target_key: 'group:10:1', display_name: 'Team Pool', group_names: ['Team Pool'], platform: 'openai', eligible: true }
      ],
      retention: 250,
      retention_hours: 72,
      schedule: { enabled: true, interval_minutes: 30, jitter_minutes: 5, pelican_cadence: 'manual', model: 'gpt-6.3-astra', reasoning_effort: 'xhigh' }
    })
    getIntelligenceTest.mockImplementation(async (id: number) => (id === 2 ? rec2 : rec1))

    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-testid="target-pill-all"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('intelligenceTests.subscriberScopeMulti')
    expect(wrapper.text()).toContain('GPT Pro20x Event')
    expect(wrapper.text()).toContain('Team Pool')
    expect(wrapper.find('[data-testid="quick-run-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="open-schedule-settings-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="override-verdict-pass"]').exists()).toBe(false)

    await wrapper.get('[data-testid="target-pill-group:10:1"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="intelligence-test-account"]').text()).toBe('Team Pool')
    wrapper.unmount()
  })

  it.each(['', '   ', undefined])('shows an unknown account fallback for unavailable historical names: %s', async (account_name) => {
    const historical = record({ account_name, display_name: undefined })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [historical],
      targets: [{ target_key: 'account:1', display_name: '', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(historical)
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[data-testid="intelligence-test-account"]').text()).toBe('intelligenceTests.unknownAccount')
    wrapper.unmount()
  })

  it('shows execution provenance and keeps the final message separate from the HTML artifact', async () => {
    const finished = record({
      status: 'succeeded',
      verdict: 'pass',
      runner: 'codex_cli',
      runner_version: '0.120.0',
      effective_model: 'gpt-actual',
      artifact_name: 'pelican-bicycle.html',
      final_message: 'Created <img src=x onerror=alert(1)>',
      output: '<html><body>Animated pelican</body></html>'
    })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [finished],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(finished)
    const wrapper = mountView()
    await flushPromises()
    const detail = wrapper.get('[aria-label="intelligenceTests.result"]')
    for (const text of ['intelligenceTests.runners.codex_cli', '0.120.0', 'gpt-actual', 'pelican-bicycle.html']) {
      expect(detail.text()).toContain(text)
    }
    const finalMessage = wrapper.get('[data-testid="intelligence-test-final-message"]')
    expect(finalMessage.element.tagName).toBe('DETAILS')
    expect(finalMessage.text()).toContain(finished.final_message)
    expect(finalMessage.find('img').exists()).toBe(false)
    expect(wrapper.get('iframe').attributes('srcdoc')).toContain('Animated pelican')
    expect(wrapper.get('iframe').attributes('srcdoc')).not.toContain('onerror')
    wrapper.unmount()
  })

  it('treats historical records without execution metadata as HTTP tests', async () => {
    const historical = record({
      runner: undefined as unknown as 'http',
      runner_version: '',
      effective_model: '',
      artifact_name: '',
      final_message: ''
    })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [historical],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(historical)
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[data-testid="intelligence-test-runner"]').text()).toBe('intelligenceTests.runners.http')
    expect(wrapper.find('[data-testid="intelligence-test-final-message"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('omits redundant actual model metadata when no mapping changed the model', async () => {
    const finished = record({ status: 'succeeded', effective_model: 'gpt-test' })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [finished],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(finished)
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).not.toContain('intelligenceTests.effectiveModel')
    wrapper.unmount()
  })

  it('ignores an older detail request when the selected result changes', async () => {
    const r1 = record({ id: 1, created_at: recentIso(5) })
    const r2 = record({ id: 2, created_at: recentIso(45) })
    const r3 = record({ id: 3, created_at: recentIso(90) })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [r1, r2, r3],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    const wrapper = mountView()
    await flushPromises()
    const stale = deferred<IntelligenceTestRecord>()
    getIntelligenceTest
      .mockReturnValueOnce(stale.promise)
      .mockResolvedValueOnce(record({ id: 3, model: 'Latest model', status: 'succeeded', verdict: 'pass', output: '<svg><text>Latest artifact</text></svg>' }))
    await wrapper.get('[data-testid="intelligence-test-record-2"]').trigger('click')
    await wrapper.get('[data-testid="intelligence-test-record-3"]').trigger('click')
    await flushPromises()
    stale.resolve(record({ id: 2, model: 'Stale model', status: 'succeeded', verdict: 'pass', output: '<svg><text>Stale artifact</text></svg>' }))
    await flushPromises()
    const detail = wrapper.get('[aria-label="intelligenceTests.result"]')
    expect(detail.text()).toContain('Latest model')
    expect(detail.text()).not.toContain('Stale model')
    expect(wrapper.get('iframe').attributes('srcdoc')).toContain('Latest artifact')
    wrapper.unmount()
  })

  it('escapes HTML in Markdown answers and copies the original output', async () => {
    const finished = record({ status: 'succeeded', verdict: 'pass', output: 'No artifact: <img src=x onerror=alert(1)>' })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [finished],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(finished)
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.get('[data-testid="intelligence-test-markdown"]').text()).toBe(finished.output)
    expect(wrapper.find('img').exists()).toBe(false)
    await wrapper.findAll('button').find((button) => button.text() === 'intelligenceTests.copyOutput')!.trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith(finished.output, 'intelligenceTests.copied')
    wrapper.unmount()
  })

  it('renders Markdown and formulas in CLI answers while preserving the original output', async () => {
    const answer = String.raw`最少需要 **21颗**，可以利用手感选取 **12颗五角星形和9颗圆形**。

- 圆形苹果味＋五角星形桃子味：至少取 \(9+12=21\) 颗。
- 圆形桃子味＋五角星形苹果味：至少取 \(16+5=21\) 颗。`
    const finished = record({ status: 'succeeded', verdict: 'pass', runner: 'codex_cli', prompt: '直接回答糖果推理题。', probe_type: 'custom', output: answer, final_message: answer })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [finished],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(finished)
    const wrapper = mountView()
    await flushPromises()
    const rendered = wrapper.get('[data-testid="intelligence-test-markdown"]')
    expect(rendered.findAll('strong').map((node) => node.text())).toEqual(['21颗', '12颗五角星形和9颗圆形'])
    expect(rendered.findAll('.katex')).toHaveLength(2)
    await wrapper.get('[data-testid="intelligence-test-source-tab"]').trigger('click')
    expect(wrapper.get('[data-testid="intelligence-test-source"]').text()).toBe(answer)
    await wrapper.get('[data-testid="intelligence-test-preview-tab"]').trigger('click')
    expect(wrapper.get('[data-testid="intelligence-test-markdown"]').findAll('strong')).toHaveLength(2)
    wrapper.unmount()
  })

  it('shows failed tasks and allows retrying a failed list request', async () => {
    listIntelligenceTests.mockRejectedValueOnce(new Error('Network unavailable'))
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe('Network unavailable')
    const failed = record({ status: 'failed', verdict: 'fail', error: 'Upstream timed out' })
    listIntelligenceTests.mockResolvedValue({
      is_admin: false,
      items: [failed],
      targets: [{ target_key: 'account:1', display_name: 'Test account', platform: 'openai' }],
      retention: 250,
      retention_hours: 72
    })
    getIntelligenceTest.mockResolvedValue(failed)
    await wrapper.findAll('button').find((button) => button.text() === 'common.refresh')!.trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe('Upstream timed out')
    wrapper.unmount()
  })

  it('stops polling and aborts outstanding requests when leaving the results page', async () => {
    const wrapper = mountView()
    await flushPromises()
    const listSignal = listIntelligenceTests.mock.calls[0]![0].signal as AbortSignal
    const detailSignal = getIntelligenceTest.mock.calls[0]![1].signal as AbortSignal
    wrapper.unmount()
    expect(listSignal.aborted).toBe(true)
    expect(detailSignal.aborted).toBe(true)
    await vi.advanceTimersByTimeAsync(15000)
    expect(listIntelligenceTests).toHaveBeenCalledTimes(1)
  })
})
