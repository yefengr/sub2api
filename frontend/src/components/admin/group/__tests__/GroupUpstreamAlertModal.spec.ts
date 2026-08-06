import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const apiMocks = vi.hoisted(() => ({
  getUpstreamGroupAlertStatus: vi.fn(),
  listAlertRules: vi.fn(),
  getEmailNotificationConfig: vi.fn(),
  createAlertRule: vi.fn(),
  updateAlertRule: vi.fn(),
  sendUpstreamGroupAlertTestEmail: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    ops: apiMocks
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn()
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

vi.mock('@/components/common/BaseDialog.vue', () => ({
  default: {
    name: 'BaseDialog',
    props: ['show', 'title', 'width'],
    template: '<div v-if="show"><slot /></div>'
  }
}))

import GroupUpstreamAlertModal from '../GroupUpstreamAlertModal.vue'

const group = {
  id: 7,
  name: 'OpenAI Main',
  platform: 'openai',
  rate_multiplier: 0.8
} as any

async function mountModal() {
  const wrapper = mount(GroupUpstreamAlertModal, {
    props: { show: true, group }
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMocks.getUpstreamGroupAlertStatus.mockResolvedValue({
    available: true,
    metrics: {
      group_id: 7,
      group_rate_multiplier: 0.8,
      account_count: 2,
      quota_account_count: 2,
      rate_account_count: 2,
      total_remaining_quota: 70,
      rate_above_ratio: 100
    }
  })
  apiMocks.listAlertRules.mockResolvedValue([])
  apiMocks.getEmailNotificationConfig.mockResolvedValue({
    alert: {
      enabled: true,
      recipients: ['ops@example.com'],
      min_severity: 'warning',
      rate_limit_per_hour: 10,
      batching_window_seconds: 0,
      include_resolved_alerts: true
    },
    report: {}
  })
  apiMocks.createAlertRule.mockImplementation(async (rule) => ({ ...rule, id: 1 }))
  apiMocks.updateAlertRule.mockImplementation(async (_id, rule) => rule)
  apiMocks.sendUpstreamGroupAlertTestEmail.mockResolvedValue({ sent: 1 })
})

describe('GroupUpstreamAlertModal', () => {
  it('打开时加载分组状态、告警规则和全局收件人', async () => {
    const wrapper = await mountModal()

    expect(apiMocks.getUpstreamGroupAlertStatus).toHaveBeenCalledWith(7)
    expect(apiMocks.listAlertRules).toHaveBeenCalledTimes(1)
    expect(apiMocks.getEmailNotificationConfig).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('ops@example.com')
  })

  it('保存时为两个启用项创建分组范围规则', async () => {
    const wrapper = await mountModal()
    const toggles = wrapper.findAll('[role="switch"]')
    await toggles[0].trigger('click')
    await toggles[1].trigger('click')
    await wrapper.find('input[type="number"]').setValue('25')

    const saveButton = wrapper.findAll('button').find((button) => button.text() === 'common.save')
    await saveButton!.trigger('click')
    await flushPromises()

    expect(apiMocks.createAlertRule).toHaveBeenCalledTimes(2)
    const quotaRule = apiMocks.createAlertRule.mock.calls[0][0]
    const rateRule = apiMocks.createAlertRule.mock.calls[1][0]
    expect(quotaRule).toMatchObject({
      metric_type: 'upstream_group_remaining_quota',
      operator: '<=',
      threshold: 25,
      enabled: true,
      filters: { group_id: 7 }
    })
    expect(rateRule).toMatchObject({
      metric_type: 'upstream_group_rate_above_ratio',
      operator: '>=',
      threshold: 100,
      enabled: true,
      filters: { group_id: 7 }
    })
  })

  it('测试邮件使用当前分组和全局收件人配置', async () => {
    const wrapper = await mountModal()
    const testButton = wrapper.findAll('button').find(
      (button) => button.text().includes('admin.groups.upstreamAlert.testEmail')
    )

    await testButton!.trigger('click')
    await flushPromises()

    expect(apiMocks.sendUpstreamGroupAlertTestEmail).toHaveBeenCalledWith(7)
  })
})
