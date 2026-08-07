import { describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key === 'admin.quotaPools.platforms.openai' ? 'OpenAI' : key
    })
  }
})

import QuotaPoolFormModal from '../QuotaPoolFormModal.vue'

const BaseDialogStub = defineComponent({
  template: '<div><slot /><slot name="footer" /></div>'
})
const ToggleStub = defineComponent({ template: '<input type="checkbox" />' })
const IconStub = defineComponent({ template: '<span />' })

const accounts = [
  { id: 1, name: 'OpenAI API', platform: 'openai', type: 'apikey' },
  { id: 2, name: 'OpenAI OAuth', platform: 'openai', type: 'oauth' },
  { id: 3, name: 'OpenAI Bedrock', platform: 'openai', type: 'bedrock' },
  { id: 4, name: 'Anthropic API', platform: 'anthropic', type: 'apikey' }
] as any[]

function mountForm() {
  return mount(QuotaPoolFormModal, {
    props: { show: true, pool: null, accounts, submitting: false },
    global: { stubs: { BaseDialog: BaseDialogStub, Toggle: ToggleStub, Icon: IconStub } }
  })
}

describe('QuotaPoolFormModal', () => {
  it('hides probe credentials for manual pools', () => {
    const wrapper = mountForm()

    expect(wrapper.find('[data-testid="quota-pool-probe-config"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="quota-pool-manual-limit"]').exists()).toBe(true)
    expect(wrapper.find('input[value="hybrid"]').exists()).toBe(false)
    expect(wrapper.get('select').text()).toContain('OpenAI')
    expect(wrapper.get('select').text()).not.toContain('platform.openai')
  })

  it('only lists same-platform API key and Bedrock source accounts', async () => {
    const wrapper = mountForm()
    await wrapper.get('input[value="auto"]').setValue(true)

    const text = wrapper.get('[data-testid="source-account-select"]').text()
    expect(text).toContain('OpenAI API')
    expect(text).toContain('OpenAI Bedrock')
    expect(text).not.toContain('OpenAI OAuth')
    expect(text).not.toContain('Anthropic API')
    expect(wrapper.find('[data-testid="quota-pool-manual-limit"]').exists()).toBe(false)
  })

  it('submits zero local total limit for automatic pools', async () => {
    const wrapper = mountForm()
    await wrapper.get('input[required]').setValue('Automatic pool')
    await wrapper.get('input[value="auto"]').setValue(true)
    await wrapper.get('[data-testid="source-account-select"]').setValue('1')
    await wrapper.get('[data-testid="quota-pool-form"]').trigger('submit')

    const emitted = wrapper.emitted('submit')
    expect(emitted).toHaveLength(1)
    expect(emitted?.[0]?.[0]).toMatchObject({
      quota_source: 'auto',
      source_account_id: 1,
      total_limit: 0
    })
  })

  it('suggests the shared usage endpoint for standalone probes', async () => {
    const wrapper = mountForm()
    await wrapper.get('input[value="auto"]').setValue(true)
    await wrapper.get('input[value="standalone"]').setValue(true)

    expect(wrapper.get('input[type="url"]').attributes('placeholder')).toBe(
      'https://api.example.com/v1/usage'
    )
  })
})
