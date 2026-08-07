<template>
  <div
    v-if="availabilityAmount"
    class="flex items-center gap-1.5 text-[10px] text-gray-600 dark:text-gray-300"
    data-test="upstream-availability"
    :title="availabilityTitle"
  >
    <span>{{ availabilityModeLabel }}</span>
    <span class="font-mono font-medium text-gray-800 dark:text-gray-100">
      {{ availabilityAmount }}
    </span>
    <span
      v-if="availabilityStale"
      class="text-amber-600 dark:text-amber-400"
      data-test="upstream-availability-stale"
    >
      {{ t('admin.accounts.upstreamBilling.availabilityStale') }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'
import { formatRelativeTime } from '@/utils/format'

const standardBalancePrecision = 2
const smallBalancePrecision = 4
const smallBalanceThreshold = 0.01

const props = defineProps<{
  account: Account
}>()

const { t } = useI18n()

const snapshot = computed(() => props.account.extra?.upstream_billing_probe)
const availability = computed(() => snapshot.value?.data?.availability)

const availabilityModeLabel = computed(() => {
  switch (availability.value?.mode) {
    case 'api_key_quota':
      return t('admin.accounts.upstreamBilling.availabilityAPIKeyQuota')
    case 'subscription':
      return t('admin.accounts.upstreamBilling.availabilitySubscription')
    case 'wallet':
      return t('admin.accounts.upstreamBilling.availabilityWallet')
    default:
      return ''
  }
})

const availabilityAmount = computed(() => {
  const value = availability.value
  if (!value) return null
  if (value.unlimited) {
    return t('admin.accounts.upstreamBilling.availabilityUnlimited')
  }
  if (typeof value.remaining !== 'number' || !Number.isFinite(value.remaining)) {
    return null
  }
  const absolute = Math.abs(value.remaining)
  const precision = absolute > 0 && absolute < smallBalanceThreshold
    ? smallBalancePrecision
    : standardBalancePrecision
  const formatted = value.remaining.toFixed(precision)
  return value.unit === 'USD' ? `$${formatted}` : `${formatted} ${value.unit}`
})

const availabilityStale = computed(() => {
  const value = snapshot.value
  if (!value) return false
  if (value.status !== 'ok') return true
  if (!value.fresh_until) return false
  const freshUntil = Date.parse(value.fresh_until)
  return Number.isFinite(freshUntil) && freshUntil <= Date.now()
})

const availabilityTitle = computed(() => {
  const receivedAt = snapshot.value?.received_at
  if (!receivedAt) return availabilityModeLabel.value
  return t('admin.accounts.upstreamBilling.availabilityUpdated', {
    time: formatRelativeTime(receivedAt)
  })
})
</script>
