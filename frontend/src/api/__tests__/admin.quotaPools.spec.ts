import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post, put, del } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  del: vi.fn()
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, post, put, delete: del }
}))

import { bindAccount, create, deleteQuotaPool, list, probe, update } from '@/api/admin/quotaPools'

describe('admin quota pool API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    del.mockReset()
  })

  it('uses paginated list and CRUD routes', async () => {
    const pool = { id: 7, name: 'OpenAI shared' }
    get.mockResolvedValueOnce({ data: { items: [pool], total: 1, page: 1, page_size: 20, pages: 1 } })
    post.mockResolvedValueOnce({ data: pool })
    put.mockResolvedValueOnce({ data: pool })
    del.mockResolvedValueOnce({ data: { message: 'ok' } })
    const payload = {
      name: 'OpenAI shared',
      platform: 'openai',
      credential_source: 'account' as const,
      source_account_id: 3,
      probe_base_url: null,
      probe_api_key: '',
      quota_source: 'manual' as const,
      total_limit: 100,
      enabled: true
    }

    await expect(list(1, 20, { platform: 'openai', search: 'shared' })).resolves.toEqual({
      items: [pool], total: 1, page: 1, page_size: 20, pages: 1
    })
    await expect(create(payload)).resolves.toEqual(pool)
    await expect(update(7, payload)).resolves.toEqual(pool)
    await expect(deleteQuotaPool(7)).resolves.toEqual({ message: 'ok' })

    expect(get).toHaveBeenCalledWith('/admin/quota-pools', {
      params: { page: 1, page_size: 20, platform: 'openai', search: 'shared' }
    })
    expect(post).toHaveBeenCalledWith('/admin/quota-pools', payload)
    expect(put).toHaveBeenCalledWith('/admin/quota-pools/7', payload)
    expect(del).toHaveBeenCalledWith('/admin/quota-pools/7')
  })

  it('probes pools and binds or unbinds accounts', async () => {
    const pool = { id: 7, remaining_quota: 12 }
    post.mockResolvedValueOnce({ data: pool })
    put.mockResolvedValueOnce({ data: { quota_pool_id: 7 } })
    put.mockResolvedValueOnce({ data: { quota_pool_id: null } })

    await expect(probe(7)).resolves.toEqual(pool)
    await expect(bindAccount(3, 7)).resolves.toBeUndefined()
    await expect(bindAccount(3, null)).resolves.toBeUndefined()

    expect(post).toHaveBeenCalledWith('/admin/quota-pools/7/probe')
    expect(put).toHaveBeenNthCalledWith(1, '/admin/accounts/3/quota-pool', { quota_pool_id: 7 })
    expect(put).toHaveBeenNthCalledWith(2, '/admin/accounts/3/quota-pool', { quota_pool_id: null })
  })
})
