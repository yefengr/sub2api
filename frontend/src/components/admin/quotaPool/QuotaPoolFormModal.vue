<template>
  <BaseDialog
    :show="show"
    :title="pool ? t('admin.quotaPools.editTitle') : t('admin.quotaPools.createTitle')"
    width="wide"
    @close="emit('close')"
  >
    <form class="space-y-5" data-testid="quota-pool-form" @submit.prevent="handleSubmit">
      <div class="grid gap-4 md:grid-cols-2">
        <div>
          <label class="input-label">{{ t('admin.quotaPools.fields.name') }}</label>
          <input v-model.trim="form.name" class="input" required maxlength="100" />
        </div>
        <div>
          <label class="input-label">{{ t('admin.quotaPools.fields.platform') }}</label>
          <select v-model="form.platform" class="input" :disabled="!!pool">
            <option v-for="option in platformOptions" :key="option" :value="option">
              {{ t(`admin.quotaPools.platforms.${option}`) }}
            </option>
          </select>
        </div>
      </div>

      <fieldset class="space-y-2">
        <legend class="input-label">{{ t('admin.quotaPools.fields.quotaSource') }}</legend>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <label
            v-for="option in quotaSourceOptions"
            :key="option"
            :class="[
              'cursor-pointer rounded-md border px-3 py-2 text-sm transition-colors',
              form.quota_source === option
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/20 dark:text-primary-300'
                : 'border-gray-200 text-gray-600 hover:border-gray-300 dark:border-dark-600 dark:text-gray-300'
            ]"
          >
            <input v-model="form.quota_source" class="sr-only" type="radio" :value="option" />
            <span class="font-medium">{{ t(`admin.quotaPools.quotaSources.${option}`) }}</span>
            <span class="mt-1 block text-xs opacity-80">
              {{ t(`admin.quotaPools.quotaSourceHints.${option}`) }}
            </span>
          </label>
        </div>
      </fieldset>

      <fieldset
        v-if="form.quota_source !== 'manual'"
        class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600"
        data-testid="quota-pool-probe-config"
      >
        <legend class="input-label">{{ t('admin.quotaPools.fields.credentialSource') }}</legend>
        <div class="flex gap-4 text-sm">
          <label class="inline-flex items-center gap-2">
            <input v-model="form.credential_source" type="radio" value="account" />
            {{ t('admin.quotaPools.credentialSources.account') }}
          </label>
          <label class="inline-flex items-center gap-2">
            <input v-model="form.credential_source" type="radio" value="standalone" />
            {{ t('admin.quotaPools.credentialSources.standalone') }}
          </label>
        </div>

        <div v-if="form.credential_source === 'account'">
          <label class="input-label">{{ t('admin.quotaPools.fields.sourceAccount') }}</label>
          <select v-model="form.source_account_id" class="input" data-testid="source-account-select">
            <option :value="null">{{ t('admin.quotaPools.selectAccount') }}</option>
            <option v-for="account in matchingAccounts" :key="account.id" :value="account.id">
              {{ account.name }} (#{{ account.id }})
            </option>
          </select>
          <p v-if="matchingAccounts.length === 0" class="mt-1 text-xs text-amber-600 dark:text-amber-400">
            {{ t('admin.quotaPools.noMatchingAccounts') }}
          </p>
        </div>

        <div v-else class="grid gap-4 md:grid-cols-2">
          <div>
            <label class="input-label">{{ t('admin.quotaPools.fields.probeBaseUrl') }}</label>
            <input
              v-model.trim="form.probe_base_url"
              class="input"
              type="url"
              placeholder="https://api.example.com/v1/usage"
            />
          </div>
          <div>
            <label class="input-label">{{ t('admin.quotaPools.fields.probeApiKey') }}</label>
            <input
              v-model.trim="form.probe_api_key"
              class="input"
              type="password"
              autocomplete="new-password"
              :placeholder="pool?.has_probe_credentials ? t('admin.quotaPools.keepExistingKey') : ''"
            />
          </div>
        </div>
      </fieldset>

      <div
        v-if="form.quota_source === 'manual'"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
        data-testid="quota-pool-manual-limit"
      >
        <div class="max-w-sm">
          <label class="input-label">{{ t('admin.quotaPools.fields.totalLimit') }}</label>
          <input v-model.number="form.total_limit" class="input" type="number" min="0" step="0.000001" />
        </div>
      </div>

      <div class="flex items-center justify-between border-t border-gray-200 pt-4 dark:border-dark-600">
        <div>
          <div class="text-sm font-medium text-gray-900 dark:text-white">
            {{ t('admin.quotaPools.fields.enabled') }}
          </div>
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.quotaPools.enabledHint') }}</p>
        </div>
        <Toggle v-model="form.enabled" />
      </div>

      <p v-if="validationError" class="text-sm text-red-600 dark:text-red-400" role="alert">
        {{ validationError }}
      </p>
    </form>

    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="submitting" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        class="btn btn-primary"
        data-testid="quota-pool-submit"
        :disabled="submitting"
        @click="handleSubmit"
      >
        <Icon v-if="submitting" name="refresh" size="sm" class="mr-2 animate-spin" />
        {{ pool ? t('common.update') : t('common.create') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'
import type {
  QuotaPool,
  QuotaPoolCredentialSource,
  QuotaPoolPayload,
  QuotaPoolSource
} from '@/api/admin'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'

interface Props {
  show: boolean
  pool: QuotaPool | null
  accounts: Account[]
  submitting: boolean
}

interface FormState {
  name: string
  platform: string
  credential_source: QuotaPoolCredentialSource
  source_account_id: number | null
  probe_base_url: string
  probe_api_key: string
  quota_source: QuotaPoolSource
  total_limit: number
  enabled: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{
  close: []
  submit: [payload: QuotaPoolPayload]
}>()
const { t } = useI18n()

const platformOptions = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok']
const quotaSourceOptions: QuotaPoolSource[] = ['manual', 'auto']
const validationError = ref('')

const form = reactive<FormState>({
  name: '',
  platform: 'openai',
  credential_source: 'account',
  source_account_id: null,
  probe_base_url: '',
  probe_api_key: '',
  quota_source: 'manual',
  total_limit: 0,
  enabled: true
})

const matchingAccounts = computed(() =>
  props.accounts.filter(
    (account) => account.platform === form.platform && (account.type === 'apikey' || account.type === 'bedrock')
  )
)

watch(
  () => [props.show, props.pool] as const,
  ([show, pool]) => {
    if (!show) return
    validationError.value = ''
    form.name = pool?.name ?? ''
    form.platform = pool?.platform ?? 'openai'
    form.credential_source = pool?.credential_source ?? 'account'
    form.source_account_id = pool?.source_account_id ?? null
    form.probe_base_url = pool?.probe_base_url ?? ''
    form.probe_api_key = ''
    form.quota_source = pool?.quota_source ?? 'manual'
    form.total_limit = pool?.total_limit ?? 0
    form.enabled = pool?.enabled ?? true
  },
  { immediate: true }
)

watch(
  () => [form.platform, form.quota_source],
  () => {
    if (
      form.source_account_id != null &&
      !matchingAccounts.value.some((account) => account.id === form.source_account_id)
    ) {
      form.source_account_id = null
    }
  }
)

function validate(): string {
  if (!form.name.trim()) return t('admin.quotaPools.validation.nameRequired')
  if (form.quota_source !== 'manual' && form.credential_source === 'account' && form.source_account_id == null) {
    return t('admin.quotaPools.validation.accountRequired')
  }
  if (
    form.quota_source !== 'manual' &&
    form.credential_source === 'standalone' &&
    !form.probe_base_url.trim()
  ) {
    return t('admin.quotaPools.validation.endpointRequired')
  }
  if (
    form.quota_source !== 'manual' &&
    form.credential_source === 'standalone' &&
    !form.probe_api_key &&
    !props.pool?.has_probe_credentials
  ) {
    return t('admin.quotaPools.validation.apiKeyRequired')
  }
  if (form.total_limit < 0) {
    return t('admin.quotaPools.validation.nonNegativeLimits')
  }
  return ''
}

function handleSubmit() {
  if (props.submitting) return
  validationError.value = validate()
  if (validationError.value) return

  emit('submit', {
    name: form.name.trim(),
    platform: form.platform,
    credential_source: form.credential_source,
    source_account_id: form.credential_source === 'account' ? form.source_account_id : null,
    probe_base_url:
      form.credential_source === 'standalone' && form.probe_base_url.trim()
        ? form.probe_base_url.trim()
        : null,
    probe_api_key: form.credential_source === 'standalone' ? form.probe_api_key.trim() : '',
    quota_source: form.quota_source,
    total_limit: form.quota_source === 'manual' ? Number(form.total_limit) || 0 : 0,
    enabled: form.enabled
  })
}
</script>
