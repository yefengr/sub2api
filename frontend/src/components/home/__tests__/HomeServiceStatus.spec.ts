import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub, type VueWrapper } from '@vue/test-utils'
import HomeServiceStatus from '../HomeServiceStatus.vue'
import type { UserMonitorView } from '@/api/channelMonitor'

const { publicList, routerPush } = vi.hoisted(() => ({
  publicList: vi.fn(),
  routerPush: vi.fn(),
}))

vi.mock('@/api/channelMonitor', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/channelMonitor')>()
  return { ...actual, publicList }
})

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>()
  return { ...actual, useRouter: () => ({ push: routerPush }) }
})

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function monitor(id: number, name: string): UserMonitorView {
  return {
    id,
    name,
    provider: 'openai',
    group_name: '',
    primary_model: 'gpt-test',
    primary_status: 'operational',
    primary_latency_ms: 100,
    primary_ping_latency_ms: 20,
    availability_7d: 99.9,
    extra_models: [],
    timeline: [],
  }
}

function mountStatus() {
  return mount(HomeServiceStatus, {
    props: { refreshSeconds: 60, detailsPath: '/login?redirect=/monitor' },
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        Icon: { template: '<span />' },
        MonitorCard: {
          props: ['item'],
          emits: ['click'],
          template: '<button class="monitor-card-stub" @click="$emit(\'click\')">{{ item.name }}</button>',
        },
      },
    },
  })
}

describe('HomeServiceStatus', () => {
  let wrapper: VueWrapper | null = null

  beforeEach(() => {
    publicList.mockReset()
    routerPush.mockReset()
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = null
  })

  it('loads the public endpoint and displays at most two nodes', async () => {
    publicList.mockResolvedValue({
      items: [monitor(1, 'Primary'), monitor(2, 'Plus'), monitor(3, 'Hidden')],
    })
    wrapper = mountStatus()
    await flushPromises()

    expect(publicList).toHaveBeenCalledOnce()
    expect(wrapper.findAll('.monitor-card-stub')).toHaveLength(2)
    expect(wrapper.text()).toContain('Primary')
    expect(wrapper.text()).toContain('Plus')
    expect(wrapper.text()).not.toContain('Hidden')
  })

  it('opens the configured details destination from a status card', async () => {
    publicList.mockResolvedValue({ items: [monitor(1, 'Primary')] })
    wrapper = mountStatus()
    await flushPromises()

    await wrapper.get('.monitor-card-stub').trigger('click')

    expect(routerPush).toHaveBeenCalledWith('/login?redirect=/monitor')
  })

  it('shows a restrained unavailable state when the public request fails', async () => {
    publicList.mockRejectedValue(new Error('network down'))
    wrapper = mountStatus()
    await flushPromises()

    expect(wrapper.text()).toContain('home.marketing.status.unavailable')
    expect(wrapper.find('.monitor-card-stub').exists()).toBe(false)
  })
})
