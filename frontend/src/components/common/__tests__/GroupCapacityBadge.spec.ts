import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import GroupCapacityBadge from '../GroupCapacityBadge.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, values?: Record<string, unknown>) =>
      values ? `${key}:${JSON.stringify(values)}` : key
  })
}))

describe('GroupCapacityBadge shared quota summary', () => {
  it('renders remaining pool quota in the existing capacity area', () => {
    const wrapper = mount(GroupCapacityBadge, {
      props: {
        concurrencyUsed: 1,
        concurrencyMax: 4,
        sessionsUsed: 0,
        sessionsMax: 0,
        rpmUsed: 0,
        rpmMax: 0,
        quotaTotalRemaining: 12.345,
        quotaStatus: 'warning',
        quotaPoolCount: 2,
        unboundAccountCount: 1
      },
      global: {
        stubs: { Icon: { template: '<span />' } }
      }
    })

    const summary = wrapper.get('[data-testid="group-quota-summary"]')
    expect(summary.text()).toContain('$12.35')
    expect(summary.text()).toContain('2')
    expect(summary.attributes('title')).toContain('12.35')
  })

  it('shows a quota summary when accounts are unbound', () => {
    const wrapper = mount(GroupCapacityBadge, {
      props: {
        concurrencyUsed: 0,
        concurrencyMax: 1,
        sessionsUsed: 0,
        sessionsMax: 0,
        rpmUsed: 0,
        rpmMax: 0,
        unboundAccountCount: 2
      },
      global: {
        stubs: { Icon: { template: '<span />' } }
      }
    })

    expect(wrapper.get('[data-testid="group-quota-summary"]').text()).toContain('$0.00')
  })
})
