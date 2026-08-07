import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'

const {
  listPools,
  listAccounts,
  createPool,
  updatePool,
  deletePool,
  probePool,
  showSuccess,
  showError
} = vi.hoisted(() => ({
  listPools: vi.fn(),
  listAccounts: vi.fn(),
  createPool: vi.fn(),
  updatePool: vi.fn(),
  deletePool: vi.fn(),
  probePool: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    quotaPools: {
      list: listPools,
      create: createPool,
      update: updatePool,
      delete: deletePool,
      probe: probePool
    },
    accounts: { list: listAccounts }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import QuotaPoolsView from '../QuotaPoolsView.vue'

const AppLayoutStub = defineComponent({ template: '<div><slot /></div>' })
const TablePageLayoutStub = defineComponent({ template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' })
const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] } },
  template: '<div data-testid="quota-pool-table"><div v-for="row in data" :key="row.id">{{ row.name }}<slot name="cell-quota" :row="row" /></div></div>'
})
const PaginationStub = defineComponent({ template: '<div data-testid="pagination" />' })
const ConfirmDialogStub = defineComponent({ template: '<div data-testid="confirm-dialog" />' })
const FormModalStub = defineComponent({
  props: { show: Boolean },
  template: '<div data-testid="quota-pool-form-modal" :data-show="show" />'
})
const IconStub = defineComponent({ template: '<span />' })

describe('QuotaPoolsView', () => {
  beforeEach(() => {
    listPools.mockReset()
    listAccounts.mockReset()
    createPool.mockReset()
    updatePool.mockReset()
    deletePool.mockReset()
    probePool.mockReset()
    showSuccess.mockReset()
    showError.mockReset()
    listPools.mockResolvedValue({
      items: [{ id: 7, name: 'OpenAI shared' }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })
    listAccounts.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
  })

  it('loads pools and source accounts on mount', async () => {
    const wrapper = mount(QuotaPoolsView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          TablePageLayout: TablePageLayoutStub,
          DataTable: DataTableStub,
          Pagination: PaginationStub,
          ConfirmDialog: ConfirmDialogStub,
          QuotaPoolFormModal: FormModalStub,
          Icon: IconStub
        }
      }
    })
    await flushPromises()

    expect(listPools).toHaveBeenCalledWith(1, 20, { platform: undefined, search: undefined })
    expect(listAccounts).toHaveBeenCalledWith(1, 200, { lite: 'true' })
    expect(wrapper.get('[data-testid="quota-pool-table"]').text()).toContain('OpenAI shared')
  })

  it('opens the form for creating a pool', async () => {
    const wrapper = mount(QuotaPoolsView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          TablePageLayout: TablePageLayoutStub,
          DataTable: DataTableStub,
          Pagination: PaginationStub,
          ConfirmDialog: ConfirmDialogStub,
          QuotaPoolFormModal: FormModalStub,
          Icon: IconStub
        }
      }
    })

    await wrapper.get('[data-testid="create-quota-pool"]').trigger('click')
    expect(wrapper.get('[data-testid="quota-pool-form-modal"]').attributes('data-show')).toBe('true')
  })

  it('shows the remaining quota returned by an automatic probe', async () => {
    listPools.mockResolvedValue({
      items: [{
        id: 8,
        name: 'Automatic shared',
        quota_source: 'auto',
        remaining_quota: 40,
        total_limit: 0,
        total_used: 80
      }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })
    const wrapper = mount(QuotaPoolsView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          TablePageLayout: TablePageLayoutStub,
          DataTable: DataTableStub,
          Pagination: PaginationStub,
          ConfirmDialog: ConfirmDialogStub,
          QuotaPoolFormModal: FormModalStub,
          Icon: IconStub
        }
      }
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="quota-pool-table"]').text()).toContain('$40.00')
  })
})
