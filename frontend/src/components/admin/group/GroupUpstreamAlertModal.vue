<template>
  <BaseDialog
    :show="show"
    :title="t('admin.groups.upstreamAlert.title')"
    width="wide"
    @close="handleClose"
  >
    <div v-if="group" class="space-y-5">
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-gray-200 pb-4 text-sm dark:border-dark-600">
        <span class="font-medium text-gray-900 dark:text-white">{{ group.name }}</span>
        <span class="text-gray-500 dark:text-gray-400">
          {{ t('admin.groups.upstreamAlert.groupRate') }}: {{ formatMultiplier(group.rate_multiplier) }}
        </span>
        <button
          type="button"
          class="ml-auto inline-flex items-center gap-1.5 text-sm font-medium text-primary-600 hover:text-primary-700 disabled:cursor-not-allowed disabled:opacity-50 dark:text-primary-400"
          :disabled="loading"
          @click="loadData"
        >
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
          {{ t('common.refresh') }}
        </button>
      </div>

      <div v-if="loading" class="flex justify-center py-10">
        <Icon name="refresh" size="lg" class="animate-spin text-primary-500" />
      </div>

      <template v-else>
        <section class="space-y-3 border-b border-gray-200 pb-5 dark:border-dark-600">
          <div class="flex items-start justify-between gap-4">
            <div>
              <h3 class="text-sm font-medium text-gray-900 dark:text-white">
                {{ t('admin.groups.upstreamAlert.quotaTitle') }}
              </h3>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.groups.upstreamAlert.quotaStatus', quotaStatusParams) }}
              </p>
            </div>
            <Toggle v-model="quotaEnabled" />
          </div>
          <label class="block max-w-xs">
            <span class="mb-1.5 block text-xs font-medium text-gray-600 dark:text-gray-300">
              {{ t('admin.groups.upstreamAlert.quotaThreshold') }}
            </span>
            <div class="relative">
              <span class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-sm text-gray-400">$</span>
              <input
                v-model.number="quotaThreshold"
                type="number"
                min="0"
                step="0.01"
                class="input pl-7"
                :disabled="!quotaEnabled"
              />
            </div>
          </label>
        </section>

        <section class="space-y-3 border-b border-gray-200 pb-5 dark:border-dark-600">
          <div class="flex items-start justify-between gap-4">
            <div>
              <h3 class="text-sm font-medium text-gray-900 dark:text-white">
                {{ t('admin.groups.upstreamAlert.rateTitle') }}
              </h3>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.groups.upstreamAlert.rateStatus', rateStatusParams) }}
              </p>
            </div>
            <Toggle v-model="rateEnabled" />
          </div>
          <div class="text-sm text-gray-600 dark:text-gray-300">
            {{ t('admin.groups.upstreamAlert.rateCondition') }}
          </div>
        </section>

        <section class="space-y-3">
          <div class="flex flex-wrap items-center gap-2 text-sm">
            <Icon name="mail" size="sm" class="text-gray-400" />
            <span class="font-medium text-gray-700 dark:text-gray-200">
              {{ t('admin.groups.upstreamAlert.recipients') }}
            </span>
            <span v-if="emailReady" class="text-gray-500 dark:text-gray-400">
              {{ recipients.join(', ') }}
            </span>
            <span v-else class="text-amber-600 dark:text-amber-400">
              {{ t('admin.groups.upstreamAlert.recipientsMissing') }}
            </span>
          </div>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="testingEmail || !emailReady"
            @click="sendTestEmail"
          >
            <Icon name="mail" size="sm" class="mr-1.5" />
            {{ testingEmail ? t('admin.groups.upstreamAlert.testingEmail') : t('admin.groups.upstreamAlert.testEmail') }}
          </button>
        </section>

        <div class="flex flex-wrap items-center justify-end gap-3 border-t border-gray-200 pt-4 dark:border-dark-600">
          <button
            v-if="hasEnabledRule"
            type="button"
            class="btn btn-secondary"
            :disabled="saving"
            @click="pauseAll"
          >
            {{ t('admin.groups.upstreamAlert.pauseAll') }}
          </button>
          <button type="button" class="btn btn-secondary" :disabled="saving" @click="handleClose">
            {{ t('common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary" :disabled="saving || !formValid" @click="saveRules">
            <Icon v-if="saving" name="refresh" size="sm" class="mr-1.5 animate-spin" />
            {{ t('common.save') }}
          </button>
        </div>
      </template>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type {
  AlertRule,
  EmailNotificationConfig,
  MetricType,
  OpsUpstreamGroupAlertStatus
} from '@/api/admin/ops'
import type { AdminGroup } from '@/types'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'

const QUOTA_METRIC: MetricType = 'upstream_group_remaining_quota'
const RATE_METRIC: MetricType = 'upstream_group_rate_above_ratio'
const RATE_THRESHOLD = 100

const props = defineProps<{
  show: boolean
  group: AdminGroup | null
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const saving = ref(false)
const testingEmail = ref(false)
const status = ref<OpsUpstreamGroupAlertStatus | null>(null)
const quotaRule = ref<AlertRule | null>(null)
const rateRule = ref<AlertRule | null>(null)
const quotaEnabled = ref(false)
const rateEnabled = ref(false)
const quotaThreshold = ref(0)
const recipients = ref<string[]>([])
const emailAlertEnabled = ref(false)

const metrics = computed(() => status.value?.metrics)
const quotaDataComplete = computed(() => Boolean(
  metrics.value && metrics.value.account_count > 0 && metrics.value.quota_account_count === metrics.value.account_count
))
const rateDataComplete = computed(() => Boolean(
  metrics.value && metrics.value.account_count > 0 && metrics.value.rate_account_count === metrics.value.account_count
))
const emailReady = computed(() => emailAlertEnabled.value && recipients.value.length > 0)
const hasEnabledRule = computed(() => Boolean(quotaRule.value?.enabled || rateRule.value?.enabled))
const formValid = computed(() => {
  if (!quotaEnabled.value) return true
  return Number.isFinite(quotaThreshold.value) && quotaThreshold.value >= 0
})
const quotaStatusParams = computed(() => ({
  remaining: quotaDataComplete.value ? formatCurrency(metrics.value!.total_remaining_quota) : '--',
  ready: metrics.value?.quota_account_count ?? 0,
  total: metrics.value?.account_count ?? 0
}))
const rateStatusParams = computed(() => ({
  ratio: rateDataComplete.value ? `${metrics.value!.rate_above_ratio.toFixed(0)}%` : '--',
  ready: metrics.value?.rate_account_count ?? 0,
  total: metrics.value?.account_count ?? 0
}))

function groupIDFromRule(rule: AlertRule): number {
  const raw = rule.filters?.group_id
  const value = typeof raw === 'string' ? Number(raw.trim()) : Number(raw)
  return Number.isInteger(value) && value > 0 ? value : 0
}

function findGroupRule(rules: AlertRule[], metric: MetricType): AlertRule | null {
  if (!props.group) return null
  return rules.find((rule) => rule.metric_type === metric && groupIDFromRule(rule) === props.group!.id) ?? null
}

function applyEmailConfig(config: EmailNotificationConfig) {
  emailAlertEnabled.value = config.alert.enabled
  recipients.value = config.alert.recipients.map((item) => item.trim()).filter(Boolean)
}

async function loadData() {
  if (!props.group) return
  loading.value = true
  try {
    const [currentStatus, rules, emailConfig] = await Promise.all([
      adminAPI.ops.getUpstreamGroupAlertStatus(props.group.id),
      adminAPI.ops.listAlertRules(),
      adminAPI.ops.getEmailNotificationConfig()
    ])
    status.value = currentStatus
    quotaRule.value = findGroupRule(rules, QUOTA_METRIC)
    rateRule.value = findGroupRule(rules, RATE_METRIC)
    quotaEnabled.value = quotaRule.value?.enabled ?? false
    rateEnabled.value = rateRule.value?.enabled ?? false
    quotaThreshold.value = quotaRule.value?.threshold ?? 0
    applyEmailConfig(emailConfig)
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.upstreamAlert.loadFailed')))
  } finally {
    loading.value = false
  }
}

function buildRule(metric: MetricType, enabled: boolean): AlertRule {
  const existing = metric === QUOTA_METRIC ? quotaRule.value : rateRule.value
  const labelKey = metric === QUOTA_METRIC ? 'quotaTitle' : 'rateTitle'
  return {
    ...existing,
    name: `${props.group!.name} - ${t(`admin.groups.upstreamAlert.${labelKey}`)}`,
    description: t('admin.groups.upstreamAlert.ruleDescription'),
    enabled,
    metric_type: metric,
    operator: metric === QUOTA_METRIC ? '<=' : '>=',
    threshold: metric === QUOTA_METRIC ? quotaThreshold.value : RATE_THRESHOLD,
    window_minutes: existing?.window_minutes ?? 1,
    sustained_minutes: existing?.sustained_minutes ?? 2,
    severity: existing?.severity ?? 'P2',
    cooldown_minutes: existing?.cooldown_minutes ?? 10,
    notify_email: true,
    filters: { ...(existing?.filters ?? {}), group_id: props.group!.id }
  }
}

async function persistRule(metric: MetricType, enabled: boolean) {
  const existing = metric === QUOTA_METRIC ? quotaRule.value : rateRule.value
  if (!existing && !enabled) return null
  const payload = buildRule(metric, enabled)
  if (existing?.id) return adminAPI.ops.updateAlertRule(existing.id, payload)
  return adminAPI.ops.createAlertRule(payload)
}

async function saveRules() {
  if (!props.group || !formValid.value) return
  saving.value = true
  try {
    await Promise.all([
      persistRule(QUOTA_METRIC, quotaEnabled.value),
      persistRule(RATE_METRIC, rateEnabled.value)
    ])
    appStore.showSuccess(t('admin.groups.upstreamAlert.saved'))
    await loadData()
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.upstreamAlert.saveFailed')))
  } finally {
    saving.value = false
  }
}

async function pauseAll() {
  quotaEnabled.value = false
  rateEnabled.value = false
  await saveRules()
}

async function sendTestEmail() {
  if (!props.group || !emailReady.value) return
  testingEmail.value = true
  try {
    const result = await adminAPI.ops.sendUpstreamGroupAlertTestEmail(props.group.id)
    appStore.showSuccess(t('admin.groups.upstreamAlert.testEmailSent', { count: result.sent }))
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.upstreamAlert.testEmailFailed')))
  } finally {
    testingEmail.value = false
  }
}

function formatCurrency(value: number): string {
  return `$${value.toFixed(2)}`
}

function formatMultiplier(value: number): string {
  return `${Number(value).toFixed(4).replace(/\.?0+$/, '')}x`
}

function handleClose() {
  if (saving.value || testingEmail.value) return
  emit('close')
}

watch(
  () => [props.show, props.group?.id] as const,
  ([show]) => {
    if (show && props.group) void loadData()
  },
  { immediate: true }
)
</script>
