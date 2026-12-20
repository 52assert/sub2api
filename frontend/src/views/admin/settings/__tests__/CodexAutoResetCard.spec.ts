import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CodexAutoResetCard from '../CodexAutoResetCard.vue'

const {
  getSettingsMock,
  updateSettingsMock,
  runNowMock,
  showSuccessMock,
  showErrorMock
} = vi.hoisted(() => ({
  getSettingsMock: vi.fn(),
  updateSettingsMock: vi.fn(),
  runNowMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn()
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showSuccess: showSuccessMock,
    showError: showErrorMock
  })
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    settings: {
      getCodexAutoResetSettings: (...args: unknown[]) => getSettingsMock(...args),
      updateCodexAutoResetSettings: (...args: unknown[]) => updateSettingsMock(...args),
      runCodexAutoResetNow: (...args: unknown[]) => runNowMock(...args)
    }
  }
}))

const state = {
  enabled: false,
  last_reset_at: '2026-12-19T21:56:02Z',
  last_checked_at: '2026-12-20T04:00:00Z',
  next_check_at: null,
  last_error: '',
  last_summary: null
}

function mountCard() {
  return mount(CodexAutoResetCard, {
    global: {
      stubs: {
        Icon: true,
        Toggle: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template:
            '<input type="checkbox" :checked="modelValue" @change="$emit(\'update:modelValue\', !modelValue)" />'
        }
      }
    }
  })
}

describe('CodexAutoResetCard', () => {
  beforeEach(() => {
    getSettingsMock.mockReset()
    updateSettingsMock.mockReset()
    runNowMock.mockReset()
    showSuccessMock.mockReset()
    showErrorMock.mockReset()
    getSettingsMock.mockResolvedValue({ ...state })
    updateSettingsMock.mockImplementation(async (enabled: boolean) => ({
      ...state,
      enabled,
      next_check_at: enabled ? '2026-12-20T05:00:00Z' : null
    }))
    runNowMock.mockResolvedValue({
      ...state,
      enabled: true,
      next_check_at: '2026-12-20T04:10:00Z'
    })
  })

  it('loads and saves the enabled toggle', async () => {
    const wrapper = mountCard()
    await flushPromises()

    expect(getSettingsMock).toHaveBeenCalledOnce()
    expect(wrapper.get('[data-testid="codex-auto-reset-last-reset"]').text()).not.toBe('—')
    expect(wrapper.get('[data-testid="codex-auto-reset-run"]').attributes('disabled')).toBeDefined()

    await wrapper.get('input[type="checkbox"]').trigger('change')
    await wrapper.get('[data-testid="codex-auto-reset-save"]').trigger('click')
    await flushPromises()

    expect(updateSettingsMock).toHaveBeenCalledWith(true)
    expect(showSuccessMock).toHaveBeenCalledWith('admin.settings.codexAutoReset.saved')
  })

  it('triggers an immediate check when enabled', async () => {
    getSettingsMock.mockResolvedValue({ ...state, enabled: true, next_check_at: '2026-12-20T05:00:00Z' })
    const wrapper = mountCard()
    await flushPromises()

    await wrapper.get('[data-testid="codex-auto-reset-run"]').trigger('click')
    await flushPromises()

    expect(runNowMock).toHaveBeenCalledOnce()
    expect(showSuccessMock).toHaveBeenCalledWith('admin.settings.codexAutoReset.runTriggered')
  })
})
