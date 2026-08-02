import { beforeEach, describe, expect, it, vi } from 'vitest'
import { publicList } from '@/api/channelMonitor'
import { apiClient } from '@/api/client'

vi.mock('@/api/client', () => ({
  apiClient: {
    get: vi.fn(),
  },
}))

describe('channel monitor public API', () => {
  beforeEach(() => {
    vi.mocked(apiClient.get).mockReset()
  })

  it('loads the anonymous homepage status endpoint with the abort signal', async () => {
    const controller = new AbortController()
    vi.mocked(apiClient.get).mockResolvedValue({ data: { items: [] } })

    await expect(publicList({ signal: controller.signal })).resolves.toEqual({ items: [] })
    expect(apiClient.get).toHaveBeenCalledWith('/public/channel-monitors', {
      signal: controller.signal,
    })
  })
})
