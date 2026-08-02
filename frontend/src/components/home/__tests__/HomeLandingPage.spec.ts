import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import HomeLandingPage from '../HomeLandingPage.vue'

const { copyToClipboard } = vi.hoisted(() => ({
  copyToClipboard: vi.fn(),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copied: false, copyToClipboard }),
}))

const defaultProps = {
  siteName: 'Test API',
  siteLogo: '/logo.svg',
  docUrl: 'https://docs.example.com',
  apiEndpoint: 'https://api.example.com',
  primaryPath: '/register',
  isAuthenticated: false,
  isDark: false,
  monitorEnabled: true,
  monitorRefreshSeconds: 60,
  currentYear: 2026,
}

function mountLanding(overrides: Partial<typeof defaultProps> = {}) {
  return mount(HomeLandingPage, {
    props: { ...defaultProps, ...overrides },
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
        HomeServiceStatus: { template: '<section id="service-status" data-testid="status-stub" />' },
      },
    },
  })
}

describe('HomeLandingPage', () => {
  beforeEach(() => {
    copyToClipboard.mockReset()
  })

  it('renders the approved headline, endpoint and public navigation order', () => {
    const wrapper = mountLanding()
    const navText = wrapper.get('header nav').text()

    expect(wrapper.text()).toContain('home.marketing.headlineStart')
    expect(wrapper.text()).toContain('home.marketing.headlineEnd')
    expect(wrapper.text()).toContain('https://api.example.com')
    expect(navText.indexOf('home.marketing.nav.status')).toBeLessThan(
      navText.indexOf('home.marketing.nav.docs'),
    )
    expect(navText).not.toContain('模型与价格')
    expect(navText).not.toContain('适配工具')
  })

  it('uses registration as the primary destination for guests', () => {
    const wrapper = mountLanding()
    const destinations = wrapper.findAllComponents(RouterLinkStub).map(link => link.props('to'))

    expect(destinations).toContain('/register')
    expect(wrapper.text()).toContain('home.marketing.getApiKey')
  })

  it('hides service-status navigation and section when monitoring is disabled', () => {
    const wrapper = mountLanding({ monitorEnabled: false })

    expect(wrapper.find('[data-testid="status-stub"]').exists()).toBe(false)
    expect(wrapper.get('header nav').text()).not.toContain('home.marketing.nav.status')
  })

  it('copies the configured endpoint', async () => {
    copyToClipboard.mockResolvedValue(true)
    const wrapper = mountLanding()

    await wrapper.get('button[title="home.marketing.copyEndpoint"]').trigger('click')

    expect(copyToClipboard).toHaveBeenCalledWith(
      'https://api.example.com',
      'home.marketing.endpointCopied',
    )
  })
})
