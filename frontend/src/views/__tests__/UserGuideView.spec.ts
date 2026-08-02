import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import UserGuideView from '../UserGuideView.vue'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {
      site_name: '测试 AI 服务',
      site_logo: '/custom-logo.png',
    },
    siteName: 'Sub2API',
    siteLogo: '',
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

function mountGuide() {
  return mount(UserGuideView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        Icon: { template: '<span />' },
      },
    },
  })
}

describe('UserGuideView', () => {
  beforeEach(() => {
    appStore.fetchPublicSettings.mockReset()
    appStore.fetchPublicSettings.mockResolvedValue(appStore.cachedPublicSettings)
    authStore.isAuthenticated = false
    authStore.isAdmin = false
  })

  it('renders the formal five-chapter user guide and its table of contents', () => {
    const wrapper = mountGuide()
    const chapterTitles = wrapper.findAll('[data-testid="user-guide-content"] h2').map(node => node.text())
    const tocLinks = wrapper.findAll('[data-testid="guide-toc"] a')

    expect(wrapper.get('h1').text()).toBe('AI 工具快速使用指南')
    expect(chapterTitles).toEqual([
      '1. 这个网站能做什么',
      '2. 五分钟开始使用',
      '3. 配置其他 AI 工具',
      '4. 查看用量与额度',
      '5. 常见问题',
    ])
    expect(wrapper.text()).not.toContain('账户与安全')
    expect(tocLinks.length).toBeGreaterThan(chapterTitles.length)
    expect(tocLinks[0].attributes('href')).toBe('#1-这个网站能做什么')
  })

  it('loads public branding and links guests back to this guide after login', async () => {
    const wrapper = mountGuide()
    await flushPromises()

    expect(appStore.fetchPublicSettings).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('测试 AI 服务')
    expect(wrapper.get('img').attributes('src')).toBe('/custom-logo.png')

    const loginLink = wrapper.findAllComponents(RouterLinkStub)
      .find(link => link.text() === '登录')
    expect(loginLink?.props('to')).toEqual({
      path: '/login',
      query: { redirect: '/docs/user-guide' },
    })
  })
})
