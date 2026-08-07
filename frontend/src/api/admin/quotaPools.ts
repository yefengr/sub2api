/**
 * Admin shared upstream quota pool API.
 */

import { apiClient } from '../client'
import type { PaginatedResponse } from '@/types'

export type QuotaPoolCredentialSource = 'account' | 'standalone'
export type QuotaPoolSource = 'manual' | 'auto'
export type QuotaPoolProbeStatus = 'unknown' | 'manual' | 'ok' | 'failed'

export interface QuotaPool {
  id: number
  name: string
  platform: string
  credential_source: QuotaPoolCredentialSource
  source_account_id?: number | null
  probe_base_url?: string | null
  has_probe_credentials: boolean
  quota_source: QuotaPoolSource
  total_limit: number
  total_used: number
  remaining_quota: number
  last_probe_at?: string | null
  fresh_until?: string | null
  probe_status: QuotaPoolProbeStatus
  last_error?: string | null
  enabled: boolean
  version: number
  created_at: string
  updated_at: string
  account_count: number
}

export interface QuotaPoolPayload {
  name: string
  platform: string
  credential_source: QuotaPoolCredentialSource
  source_account_id: number | null
  probe_base_url: string | null
  probe_api_key: string
  quota_source: QuotaPoolSource
  total_limit: number
  enabled: boolean
}

export interface GroupQuotaSummary {
  group_id: number
  account_count?: number
  covered_account_count?: number
  total_remaining: number
  quota_status: string
  pool_count: number
  unbound_account_count: number
  updated_at: string
}

export async function list(
  page: number = 1,
  pageSize: number = 20,
  filters?: { platform?: string; search?: string }
): Promise<PaginatedResponse<QuotaPool>> {
  const { data } = await apiClient.get<PaginatedResponse<QuotaPool>>('/admin/quota-pools', {
    params: { page, page_size: pageSize, ...filters }
  })
  return data
}

export async function getById(id: number): Promise<QuotaPool> {
  const { data } = await apiClient.get<QuotaPool>(`/admin/quota-pools/${id}`)
  return data
}

export async function create(payload: QuotaPoolPayload): Promise<QuotaPool> {
  const { data } = await apiClient.post<QuotaPool>('/admin/quota-pools', payload)
  return data
}

export async function update(id: number, payload: QuotaPoolPayload): Promise<QuotaPool> {
  const { data } = await apiClient.put<QuotaPool>(`/admin/quota-pools/${id}`, payload)
  return data
}

export async function deleteQuotaPool(id: number): Promise<{ message: string }> {
  const { data } = await apiClient.delete<{ message: string }>(`/admin/quota-pools/${id}`)
  return data
}

/**
 * The backend service already implements probing; this endpoint is the expected admin exposure.
 */
export async function probe(id: number): Promise<QuotaPool> {
  const { data } = await apiClient.post<QuotaPool>(`/admin/quota-pools/${id}/probe`)
  return data
}

export async function bindAccount(accountId: number, quotaPoolId: number | null): Promise<void> {
  await apiClient.put(`/admin/accounts/${accountId}/quota-pool`, { quota_pool_id: quotaPoolId })
}

export const quotaPoolsAPI = {
  list,
  getById,
  create,
  update,
  delete: deleteQuotaPool,
  probe,
  bindAccount
}

export default quotaPoolsAPI
