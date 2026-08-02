<template>
  <div
    data-testid="default-home"
    class="min-h-screen bg-white text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 bg-white/95 dark:border-dark-800 dark:bg-dark-950/95">
      <nav class="mx-auto flex min-h-[68px] max-w-6xl items-center justify-between gap-6 px-4 sm:px-6" :aria-label="t('home.marketing.mainNav')">
        <router-link to="/home" class="flex min-h-11 min-w-0 items-center gap-2.5">
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-9 w-9 shrink-0 rounded-lg object-contain" />
          <span class="truncate text-base font-bold">{{ siteName }}</span>
        </router-link>

        <div class="hidden items-center gap-7 text-sm text-gray-600 md:flex dark:text-dark-300">
          <a v-if="monitorEnabled" class="flex min-h-11 items-center hover:text-primary-700 dark:hover:text-primary-400" href="#service-status">
            {{ t('home.marketing.nav.status') }}
          </a>
          <a
            v-if="docUrl"
            class="flex min-h-11 items-center hover:text-primary-700 dark:hover:text-primary-400"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
          >
            {{ t('home.marketing.nav.docs') }}
          </a>
          <RouterLink v-else class="flex min-h-11 items-center hover:text-primary-700 dark:hover:text-primary-400" to="/docs/user-guide">
            {{ t('home.marketing.nav.docs') }}
          </RouterLink>
        </div>

        <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <LocaleSwitcher />
          <button
            type="button"
            class="flex h-11 w-11 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 hover:text-gray-800 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="emit('toggleTheme')"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            v-if="!isAuthenticated"
            to="/login"
            class="hidden min-h-11 items-center px-2 text-sm font-semibold text-gray-700 hover:text-primary-700 sm:inline-flex dark:text-dark-200 dark:hover:text-primary-400"
          >
            {{ t('home.login') }}
          </router-link>
          <router-link
            :to="primaryPath"
            class="inline-flex min-h-11 items-center justify-center rounded-lg bg-primary-600 px-3.5 text-sm font-semibold text-white hover:bg-primary-700 sm:px-5"
          >
            {{ primaryActionLabel }}
          </router-link>
        </div>
      </nav>
    </header>

    <main>
      <section class="mx-auto flex min-h-[710px] max-w-6xl flex-col items-center justify-center px-4 py-12 text-center sm:px-6 sm:py-16">
        <p class="mb-4 text-sm font-bold text-primary-700 dark:text-primary-400">
          {{ t('home.marketing.eyebrow') }}
        </p>
        <h1 class="max-w-5xl text-4xl font-extrabold leading-tight sm:text-5xl lg:text-6xl">
          <span class="text-primary-600 dark:text-primary-400">{{ t('home.marketing.headlineStart') }}</span>{{ t('home.marketing.headlineEnd') }}
        </h1>
        <p class="mt-5 max-w-3xl text-base leading-7 text-gray-600 sm:text-lg dark:text-dark-300">
          {{ t('home.marketing.description') }}
        </p>

        <div class="mt-7 flex w-full flex-col justify-center gap-3 sm:w-auto sm:flex-row">
          <router-link
            :to="primaryPath"
            class="inline-flex min-h-12 items-center justify-center gap-2 rounded-lg bg-primary-600 px-6 text-sm font-semibold text-white hover:bg-primary-700"
          >
            {{ primaryActionLabel }}
            <Icon name="arrowRight" size="sm" :stroke-width="2" />
          </router-link>
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex min-h-12 items-center justify-center gap-2 rounded-lg border border-gray-300 bg-white px-6 text-sm font-semibold text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-900 dark:text-dark-200 dark:hover:bg-dark-800"
          >
            <Icon name="book" size="sm" />
            {{ t('home.marketing.viewDocs') }}
          </a>
          <RouterLink
            v-else
            to="/docs/user-guide"
            class="inline-flex min-h-12 items-center justify-center gap-2 rounded-lg border border-gray-300 bg-white px-6 text-sm font-semibold text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-900 dark:text-dark-200 dark:hover:bg-dark-800"
          >
            <Icon name="book" size="sm" />
            {{ t('home.marketing.viewDocs') }}
          </RouterLink>
        </div>

        <div class="mt-10 w-full max-w-4xl" :aria-label="t('home.marketing.gatewayAria')">
          <FlowTokens :label="t('home.marketing.toolsLabel')" :items="toolItems" />
          <FlowConnector />

          <div class="overflow-hidden rounded-lg border border-primary-300 bg-white text-left shadow-lg shadow-gray-900/5 dark:border-primary-800 dark:bg-dark-900">
            <div class="grid min-h-[74px] grid-cols-[44px_minmax(0,1fr)_44px] items-center gap-3 px-3 py-3 sm:px-4">
              <span class="grid h-11 w-11 place-items-center rounded-lg bg-primary-50 text-primary-700 dark:bg-primary-950/50 dark:text-primary-300">
                <Icon name="server" size="md" />
              </span>
              <span class="min-w-0">
                <span class="block text-xs font-bold text-primary-700 dark:text-primary-400">{{ t('home.marketing.endpointLabel') }}</span>
                <code class="mt-1 block truncate text-xs font-semibold text-gray-800 sm:text-base dark:text-gray-100">{{ apiEndpoint }}</code>
              </span>
              <button
                type="button"
                class="flex h-11 w-11 items-center justify-center rounded-lg border border-gray-300 text-gray-500 hover:bg-gray-50 hover:text-primary-700 dark:border-dark-600 dark:text-dark-300 dark:hover:bg-dark-800"
                :title="t('home.marketing.copyEndpoint')"
                @click="copyEndpoint"
              >
                <Icon :name="copied ? 'check' : 'copy'" size="sm" />
              </button>
            </div>
            <div class="flex flex-wrap items-center justify-center gap-x-6 gap-y-1.5 border-t border-primary-100 px-3 py-2 text-[11px] font-semibold text-gray-500 dark:border-primary-900 dark:text-dark-400">
              <span v-for="protocol in protocols" :key="protocol" class="inline-flex items-center gap-1.5">
                <span class="h-1 w-1 rounded-full bg-primary-500/70"></span>{{ protocol }}
              </span>
            </div>
          </div>

          <FlowConnector />
          <FlowTokens :label="t('home.marketing.modelsLabel')" :items="modelItems" />
        </div>
      </section>

      <section class="border-y border-gray-200 bg-gray-50 py-14 dark:border-dark-800 dark:bg-dark-900/60">
        <div class="mx-auto max-w-6xl px-4 sm:px-6">
          <div class="text-center">
            <p class="text-sm font-bold text-primary-700 dark:text-primary-400">{{ t('home.marketing.benefits.label') }}</p>
            <h2 class="mt-2 text-2xl font-bold sm:text-3xl">{{ t('home.marketing.benefits.title') }}</h2>
          </div>
          <div class="mt-10 grid gap-8 md:grid-cols-3 md:gap-0">
            <article
              v-for="(benefit, index) in benefits"
              :key="benefit.title"
              class="px-5 text-center md:px-10"
              :class="index > 0 ? 'md:border-l md:border-gray-200 md:dark:border-dark-700' : ''"
            >
              <span class="mx-auto grid h-11 w-11 place-items-center rounded-lg border border-primary-200 bg-white text-primary-700 dark:border-primary-800 dark:bg-dark-900 dark:text-primary-400">
                <Icon :name="benefit.icon" size="md" />
              </span>
              <h3 class="mt-4 text-base font-bold">{{ benefit.title }}</h3>
              <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-dark-400">{{ benefit.description }}</p>
            </article>
          </div>
        </div>
      </section>

      <section id="quick-start" class="scroll-mt-4 py-14 sm:py-16">
        <div class="mx-auto max-w-6xl px-4 sm:px-6">
          <div class="text-center">
            <p class="text-sm font-bold text-primary-700 dark:text-primary-400">{{ t('home.marketing.quickStart.label') }}</p>
            <h2 class="mt-2 text-2xl font-bold sm:text-3xl">{{ t('home.marketing.quickStart.title') }}</h2>
          </div>
          <div class="mt-10 grid gap-7 md:grid-cols-3 md:gap-0">
            <article
              v-for="(step, index) in steps"
              :key="step.title"
              class="grid grid-cols-[48px_1fr] gap-x-4 text-left md:block md:px-10 md:text-center"
              :class="index > 0 ? 'md:border-l md:border-gray-200 md:dark:border-dark-700' : ''"
            >
              <span class="row-span-2 grid h-12 w-12 place-items-center rounded-full border border-primary-200 bg-primary-50 text-sm font-extrabold text-primary-700 md:mx-auto dark:border-primary-800 dark:bg-primary-950/40 dark:text-primary-300">
                {{ String(index + 1).padStart(2, '0') }}
              </span>
              <h3 class="text-base font-bold md:mt-4">{{ step.title }}</h3>
              <p class="mt-1 text-sm leading-6 text-gray-600 md:mt-2 dark:text-dark-400">{{ step.description }}</p>
            </article>
          </div>
        </div>
      </section>

      <HomeServiceStatus
        v-if="monitorEnabled"
        :refresh-seconds="monitorRefreshSeconds"
        :details-path="isAuthenticated ? '/monitor' : '/login?redirect=/monitor'"
      />
    </main>

    <footer class="border-t border-gray-200 bg-gray-50 dark:border-dark-800 dark:bg-dark-900/60">
      <div class="mx-auto flex min-h-[84px] max-w-6xl flex-col items-start justify-center gap-2 px-4 py-5 text-sm text-gray-500 sm:flex-row sm:items-center sm:justify-between sm:px-6 dark:text-dark-400">
        <span>&copy; {{ currentYear }} {{ siteName }}</span>
        <div class="flex flex-wrap gap-5">
          <a v-if="monitorEnabled" href="#service-status" class="inline-flex min-h-11 items-center hover:text-primary-700 dark:hover:text-primary-400">{{ t('home.marketing.nav.status') }}</a>
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="inline-flex min-h-11 items-center hover:text-primary-700 dark:hover:text-primary-400">{{ t('home.marketing.nav.docs') }}</a>
          <RouterLink v-else to="/docs/user-guide" class="inline-flex min-h-11 items-center hover:text-primary-700 dark:hover:text-primary-400">{{ t('home.marketing.nav.docs') }}</RouterLink>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import FlowConnector from './FlowConnector.vue'
import FlowTokens, { type FlowTokenItem } from './FlowTokens.vue'
import HomeServiceStatus from './HomeServiceStatus.vue'
import { useClipboard } from '@/composables/useClipboard'

const props = defineProps<{
  siteName: string
  siteLogo: string
  docUrl: string
  apiEndpoint: string
  primaryPath: string
  isAuthenticated: boolean
  isDark: boolean
  monitorEnabled: boolean
  monitorRefreshSeconds: number
  currentYear: number
}>()

const emit = defineEmits<{ (event: 'toggleTheme'): void }>()
const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()

const primaryActionLabel = computed(() => props.isAuthenticated
  ? t('home.goToDashboard')
  : t('home.marketing.getApiKey'))

const toolItems = computed<FlowTokenItem[]>(() => [
  { label: 'Claude Code', mark: 'C', colorClass: 'bg-orange-50 text-orange-700 dark:bg-orange-950/40 dark:text-orange-300' },
  { label: 'Codex', mark: 'CX', colorClass: 'bg-gray-100 text-gray-700 dark:bg-dark-800 dark:text-dark-200' },
  { label: 'Cursor', mark: 'CU', colorClass: 'bg-slate-100 text-slate-700 dark:bg-dark-800 dark:text-dark-200' },
  { label: 'OpenCode', mark: 'OC', colorClass: 'bg-violet-50 text-violet-700 dark:bg-violet-950/40 dark:text-violet-300' },
  { label: 'Cherry Studio', mark: 'CS', colorClass: 'bg-rose-50 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300' },
  { label: t('home.marketing.moreTools'), mark: '+', colorClass: 'bg-primary-50 text-primary-700 dark:bg-primary-950/50 dark:text-primary-300' },
])

const modelItems = computed<FlowTokenItem[]>(() => [
  { label: 'Claude', mark: 'C', colorClass: 'bg-orange-50 text-orange-700 dark:bg-orange-950/40 dark:text-orange-300' },
  { label: 'GPT', mark: 'G', colorClass: 'bg-gray-100 text-gray-700 dark:bg-dark-800 dark:text-dark-200' },
  { label: 'Gemini', mark: 'G', colorClass: 'bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-300' },
  { label: 'DeepSeek', mark: 'DS', colorClass: 'bg-indigo-50 text-indigo-700 dark:bg-indigo-950/40 dark:text-indigo-300' },
  { label: 'Grok', mark: 'G', colorClass: 'bg-slate-100 text-slate-700 dark:bg-dark-800 dark:text-dark-200' },
  { label: t('home.marketing.moreModels'), mark: '+', colorClass: 'bg-primary-50 text-primary-700 dark:bg-primary-950/50 dark:text-primary-300' },
])

const protocols = computed(() => [
  t('home.marketing.protocols.openai'),
  t('home.marketing.protocols.anthropic'),
  t('home.marketing.protocols.gemini'),
])

const benefits = computed(() => [
  { icon: 'copy' as const, title: t('home.marketing.benefits.single.title'), description: t('home.marketing.benefits.single.description') },
  { icon: 'swap' as const, title: t('home.marketing.benefits.switch.title'), description: t('home.marketing.benefits.switch.description') },
  { icon: 'chart' as const, title: t('home.marketing.benefits.usage.title'), description: t('home.marketing.benefits.usage.description') },
])

const steps = computed(() => [
  { title: t('home.marketing.quickStart.key.title'), description: t('home.marketing.quickStart.key.description') },
  { title: t('home.marketing.quickStart.tool.title'), description: t('home.marketing.quickStart.tool.description') },
  { title: t('home.marketing.quickStart.model.title'), description: t('home.marketing.quickStart.model.description') },
])

async function copyEndpoint() {
  await copyToClipboard(props.apiEndpoint, t('home.marketing.endpointCopied'))
}
</script>
