<template>
  <section
    id="service-status"
    data-testid="home-service-status"
    class="scroll-mt-4 border-t border-gray-200 bg-gray-50 py-14 sm:py-16 dark:border-dark-800 dark:bg-dark-900/60"
    :aria-labelledby="statusTitleId"
  >
    <div class="mx-auto max-w-6xl px-4 sm:px-6">
      <div class="text-center">
        <h2 :id="statusTitleId" class="text-2xl font-bold sm:text-3xl">
          {{ t('home.marketing.status.title') }}
        </h2>
        <p class="mt-2 text-sm text-gray-600 dark:text-dark-400">
          {{ t('home.marketing.status.description') }}
        </p>
      </div>

      <div
        v-if="loading && items.length === 0"
        class="mt-9 grid gap-5 md:grid-cols-2"
        aria-busy="true"
      >
        <div
          v-for="index in homepageMonitorLimit"
          :key="index"
          class="min-h-[280px] animate-pulse rounded-2xl border border-gray-200 bg-white p-5 dark:border-dark-700 dark:bg-dark-800"
        >
          <div class="h-11 rounded-lg bg-gray-100 dark:bg-dark-700"></div>
          <div class="mt-5 grid grid-cols-2 gap-2">
            <div class="h-16 rounded-xl bg-gray-100 dark:bg-dark-700"></div>
            <div class="h-16 rounded-xl bg-gray-100 dark:bg-dark-700"></div>
          </div>
          <div class="mt-5 h-24 rounded-xl bg-gray-100 dark:bg-dark-700"></div>
        </div>
      </div>

      <div
        v-else-if="loadFailed || items.length === 0"
        class="mx-auto mt-9 flex min-h-28 max-w-2xl items-center justify-center rounded-lg border border-gray-200 bg-white px-5 text-center text-sm text-gray-500 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-400"
        role="status"
      >
        {{ loadFailed ? t('home.marketing.status.unavailable') : t('home.marketing.status.empty') }}
      </div>

      <div v-else class="mt-9 grid gap-5 md:grid-cols-2">
        <MonitorCard
          v-for="item in visibleItems"
          :key="item.id"
          :item="item"
          window="7d"
          :availability-value="item.availability_7d ?? null"
          :countdown-seconds="countdown"
          @click="openDetails"
        />
      </div>

      <div v-if="items.length > 0" class="mt-7 text-center">
        <router-link
          :to="detailsPath"
          class="inline-flex min-h-11 items-center gap-2 text-sm font-semibold text-primary-700 hover:text-primary-800 dark:text-primary-400 dark:hover:text-primary-300"
        >
          {{ t('home.marketing.status.viewAll') }}
          <Icon name="arrowRight" size="sm" :stroke-width="2" />
        </router-link>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { publicList, type UserMonitorView } from '@/api/channelMonitor'
import MonitorCard from '@/components/user/monitor/MonitorCard.vue'
import Icon from '@/components/icons/Icon.vue'

const HOMEPAGE_MONITOR_LIMIT = 2
const MIN_REFRESH_SECONDS = 15
const TIMER_TICK_MS = 1000
const STATUS_TITLE_ID = 'home-service-status-title'

const props = defineProps<{
  refreshSeconds: number
  detailsPath: string
}>()

const { t } = useI18n()
const router = useRouter()
const items = ref<UserMonitorView[]>([])
const loading = ref(false)
const loadFailed = ref(false)
const countdown = ref(normalizedRefreshSeconds())
const homepageMonitorLimit = HOMEPAGE_MONITOR_LIMIT
const statusTitleId = STATUS_TITLE_ID
const visibleItems = computed(() => items.value.slice(0, HOMEPAGE_MONITOR_LIMIT))

let abortController: AbortController | null = null
let timerID: number | null = null

function normalizedRefreshSeconds(): number {
  return Math.max(MIN_REFRESH_SECONDS, props.refreshSeconds || MIN_REFRESH_SECONDS)
}

async function loadMonitors(silent = false) {
  if (loading.value) return
  abortController?.abort()
  const controller = new AbortController()
  abortController = controller
  loading.value = true
  if (!silent) loadFailed.value = false

  try {
    const response = await publicList({ signal: controller.signal })
    if (controller.signal.aborted || abortController !== controller) return
    items.value = response.items || []
    loadFailed.value = false
  } catch (error: unknown) {
    const requestError = error as { name?: string; code?: string }
    if (requestError?.name === 'AbortError' || requestError?.code === 'ERR_CANCELED') return
    loadFailed.value = true
  } finally {
    if (abortController === controller) {
      loading.value = false
      countdown.value = normalizedRefreshSeconds()
      abortController = null
    }
  }
}

function startTimer() {
  timerID = window.setInterval(() => {
    if (document.hidden || loading.value) return
    countdown.value -= 1
    if (countdown.value > 0) return
    countdown.value = normalizedRefreshSeconds()
    void loadMonitors(true)
  }, TIMER_TICK_MS)
}

function openDetails() {
  void router.push(props.detailsPath)
}

onMounted(() => {
  void loadMonitors()
  startTimer()
})

onBeforeUnmount(() => {
  abortController?.abort()
  if (timerID !== null) window.clearInterval(timerID)
})
</script>
