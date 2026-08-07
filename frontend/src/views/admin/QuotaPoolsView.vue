<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-wrap items-center gap-3">
          <div class="relative w-full sm:w-64">
            <Icon
              name="search"
              size="md"
              class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400"
            />
            <input
              v-model="searchQuery"
              class="input pl-10"
              :placeholder="t('admin.quotaPools.searchPlaceholder')"
              @input="handleSearch"
            />
          </div>
          <select v-model="platformFilter" class="input w-full sm:w-44" @change="handleFilterChange">
            <option value="">{{ t('admin.quotaPools.allPlatforms') }}</option>
            <option v-for="platform in platformOptions" :key="platform" :value="platform">
              {{ t(`admin.quotaPools.platforms.${platform}`) }}
            </option>
          </select>
          <div class="flex flex-1 justify-end gap-2">
            <button class="btn btn-secondary" :disabled="loading" :title="t('common.refresh')" @click="loadPools">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button class="btn btn-primary" data-testid="create-quota-pool" @click="openCreate">
              <Icon name="plus" size="md" class="mr-2" />
              {{ t('admin.quotaPools.createAction') }}
            </button>
          </div>
        </div>
      </template>

      <template #table>
        <DataTable :columns="columns" :data="pools" :loading="loading">
          <template #cell-name="{ row }">
            <div>
              <div class="font-medium text-gray-900 dark:text-white">{{ row.name }}</div>
              <div class="mt-0.5 text-xs text-gray-500">#{{ row.id }}</div>
            </div>
          </template>

          <template #cell-platform="{ value }">
            <span class="badge badge-gray">{{ t(`admin.quotaPools.platforms.${value}`) }}</span>
          </template>

          <template #cell-source="{ row }">
            <div class="text-xs">
              <div class="font-medium text-gray-700 dark:text-gray-200">
                {{ t(`admin.quotaPools.credentialSources.${row.credential_source}`) }}
              </div>
              <div class="mt-0.5 text-gray-500 dark:text-gray-400">
                {{ sourceDescription(row) }}
              </div>
            </div>
          </template>

          <template #cell-quota="{ row }">
            <div class="min-w-40 space-y-1 text-xs">
              <div class="flex items-center justify-between gap-3">
                <span class="text-gray-500">{{ t('admin.quotaPools.remaining') }}</span>
                <span class="font-mono font-semibold text-gray-900 dark:text-white">
                  {{ formatQuota(effectiveTotalRemaining(row)) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-3 text-gray-500">
                <span>{{ t('admin.quotaPools.totalUsage') }}</span>
                <span class="font-mono">
                  {{ row.quota_source === 'manual' ? formatUsage(row.total_used, row.total_limit) : t('admin.quotaPools.probedValue') }}
                </span>
              </div>
            </div>
          </template>

          <template #cell-status="{ row }">
            <div class="space-y-1">
              <span :class="['badge', statusClass(row.probe_status)]">
                {{ t(`admin.quotaPools.probeStatuses.${row.probe_status}`) }}
              </span>
              <div class="text-xs text-gray-500 dark:text-gray-400">
                {{ row.enabled ? t('common.enabled') : t('common.disabled') }}
              </div>
              <div v-if="row.last_error" class="max-w-48 truncate text-xs text-red-500" :title="row.last_error">
                {{ row.last_error }}
              </div>
            </div>
          </template>

          <template #cell-accounts="{ row }">
            <span class="font-mono text-sm">{{ row.account_count }}</span>
          </template>

          <template #cell-updated_at="{ row }">
            <div class="text-xs text-gray-600 dark:text-gray-300">
              <div>{{ formatDateTime(row.updated_at) }}</div>
              <div v-if="row.last_probe_at" class="mt-0.5 text-gray-400">
                {{ t('admin.quotaPools.lastProbe') }}: {{ formatDateTime(row.last_probe_at) }}
              </div>
            </div>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex items-center justify-end gap-1">
              <button
                v-if="row.quota_source !== 'manual'"
                class="rounded p-2 text-gray-500 hover:bg-gray-100 hover:text-cyan-600 dark:hover:bg-dark-700"
                :disabled="probingIds.has(row.id)"
                :title="t('admin.quotaPools.probeAction')"
                @click="handleProbe(row)"
              >
                <Icon name="play" size="sm" :class="probingIds.has(row.id) ? 'animate-pulse' : ''" />
              </button>
              <button
                class="rounded p-2 text-gray-500 hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700"
                :title="t('common.edit')"
                @click="openEdit(row)"
              >
                <Icon name="edit" size="sm" />
              </button>
              <button
                class="rounded p-2 text-gray-500 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20"
                :title="t('common.delete')"
                @click="deletingPool = row"
              >
                <Icon name="trash" size="sm" />
              </button>
            </div>
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.pageSize"
          @update:page="handlePageChange"
          @update:page-size="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>

    <QuotaPoolFormModal
      :show="showForm"
      :pool="editingPool"
      :accounts="accounts"
      :submitting="submitting"
      @close="closeForm"
      @submit="handleSubmit"
    />

    <ConfirmDialog
      :show="!!deletingPool"
      :title="t('admin.quotaPools.deleteTitle')"
      :message="t('admin.quotaPools.deleteMessage', { name: deletingPool?.name ?? '' })"
      :confirm-text="t('common.delete')"
      danger
      @confirm="handleDelete"
      @cancel="deletingPool = null"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { QuotaPool, QuotaPoolPayload } from '@/api/admin'
import type { Account } from '@/types'
import type { Column } from '@/components/common/types'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import QuotaPoolFormModal from '@/components/admin/quotaPool/QuotaPoolFormModal.vue'

const { t } = useI18n()
const appStore = useAppStore()
const platformOptions = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok']

const pools = ref<QuotaPool[]>([])
const accounts = ref<Account[]>([])
const loading = ref(false)
const submitting = ref(false)
const showForm = ref(false)
const editingPool = ref<QuotaPool | null>(null)
const deletingPool = ref<QuotaPool | null>(null)
const probingIds = reactive(new Set<number>())
const searchQuery = ref('')
const platformFilter = ref('')
const pagination = reactive({ page: 1, pageSize: 20, total: 0, pages: 1 })
let searchTimer: ReturnType<typeof setTimeout> | undefined

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.quotaPools.columns.name') },
  { key: 'platform', label: t('admin.quotaPools.columns.platform') },
  { key: 'source', label: t('admin.quotaPools.columns.source') },
  { key: 'quota', label: t('admin.quotaPools.columns.quota') },
  { key: 'status', label: t('admin.quotaPools.columns.status') },
  { key: 'accounts', label: t('admin.quotaPools.columns.accounts') },
  { key: 'updated_at', label: t('admin.quotaPools.columns.updatedAt') },
  { key: 'actions', label: t('admin.quotaPools.columns.actions') }
])

const accountNames = computed(() => new Map(accounts.value.map((account) => [account.id, account.name])))

async function loadPools() {
  loading.value = true
  try {
    const response = await adminAPI.quotaPools.list(pagination.page, pagination.pageSize, {
      platform: platformFilter.value || undefined,
      search: searchQuery.value.trim() || undefined
    })
    pools.value = response.items
    pagination.total = response.total
    pagination.pages = response.pages
  } catch (error: any) {
    appStore.showError(error.message || t('admin.quotaPools.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadAccounts() {
  try {
    const response = await adminAPI.accounts.list(1, 200, { lite: 'true' })
    accounts.value = response.items
  } catch (error) {
    console.error('Failed to load quota pool source accounts:', error)
  }
}

function handleSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    pagination.page = 1
    loadPools()
  }, 300)
}

function handleFilterChange() {
  pagination.page = 1
  loadPools()
}

function handlePageChange(page: number) {
  pagination.page = page
  loadPools()
}

function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.page = 1
  loadPools()
}

function openCreate() {
  editingPool.value = null
  showForm.value = true
}

function openEdit(pool: QuotaPool) {
  editingPool.value = pool
  showForm.value = true
}

function closeForm() {
  if (submitting.value) return
  showForm.value = false
  editingPool.value = null
}

async function handleSubmit(payload: QuotaPoolPayload) {
  submitting.value = true
  try {
    if (editingPool.value) {
      await adminAPI.quotaPools.update(editingPool.value.id, payload)
      appStore.showSuccess(t('admin.quotaPools.updateSuccess'))
    } else {
      await adminAPI.quotaPools.create(payload)
      appStore.showSuccess(t('admin.quotaPools.createSuccess'))
    }
    showForm.value = false
    editingPool.value = null
    await loadPools()
  } catch (error: any) {
    appStore.showError(error.message || t('admin.quotaPools.saveFailed'))
  } finally {
    submitting.value = false
  }
}

async function handleDelete() {
  const pool = deletingPool.value
  if (!pool) return
  try {
    await adminAPI.quotaPools.delete(pool.id)
    deletingPool.value = null
    appStore.showSuccess(t('admin.quotaPools.deleteSuccess'))
    await loadPools()
  } catch (error: any) {
    appStore.showError(error.message || t('admin.quotaPools.deleteFailed'))
  }
}

async function handleProbe(pool: QuotaPool) {
  if (probingIds.has(pool.id)) return
  probingIds.add(pool.id)
  try {
    await adminAPI.quotaPools.probe(pool.id)
    appStore.showSuccess(t('admin.quotaPools.probeSuccess'))
  } catch (error: any) {
    appStore.showError(error.message || t('admin.quotaPools.probeFailed'))
  } finally {
    probingIds.delete(pool.id)
    await loadPools()
  }
}

function sourceDescription(pool: QuotaPool): string {
  if (pool.credential_source === 'account' && pool.source_account_id) {
    return accountNames.value.get(pool.source_account_id) || `#${pool.source_account_id}`
  }
  return pool.probe_base_url || t('admin.quotaPools.noEndpoint')
}

function formatQuota(value: number): string {
  return `$${Number(value || 0).toFixed(2)}`
}

function effectiveTotalRemaining(pool: QuotaPool): number {
  return Math.max(0, Number(pool.remaining_quota || 0))
}

function formatUsage(used: number, limit: number): string {
  if (!limit || limit <= 0) return t('admin.quotaPools.unlimited')
  return `${formatQuota(used)} / ${formatQuota(limit)}`
}

function statusClass(status: QuotaPool['probe_status']): string {
  if (status === 'ok') return 'badge-success'
  if (status === 'failed') return 'badge-danger'
  return 'badge-gray'
}

onMounted(() => {
  loadPools()
  loadAccounts()
})
</script>
