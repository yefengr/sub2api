<template>
  <div class="min-h-screen bg-white text-gray-900 dark:bg-dark-950 dark:text-white">
    <header class="sticky top-0 z-30 border-b border-gray-200 bg-white/95 backdrop-blur dark:border-dark-800 dark:bg-dark-950/95">
      <nav class="mx-auto flex min-h-[68px] max-w-6xl items-center justify-between gap-4 px-4 sm:px-6" aria-label="用户指南导航">
        <RouterLink to="/home" class="flex min-w-0 items-center gap-2.5">
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-9 w-9 shrink-0 rounded-lg object-contain" />
          <span class="truncate text-base font-bold">{{ siteName }}</span>
        </RouterLink>

        <div class="flex shrink-0 items-center gap-2">
          <RouterLink
            to="/home"
            class="hidden min-h-11 items-center gap-2 px-2 text-sm font-semibold text-gray-600 hover:text-primary-700 sm:inline-flex dark:text-dark-300 dark:hover:text-primary-400"
          >
            <Icon name="home" size="sm" />
            返回首页
          </RouterLink>
          <RouterLink
            :to="actionTarget"
            class="inline-flex min-h-11 items-center justify-center rounded-lg bg-primary-600 px-4 text-sm font-semibold text-white hover:bg-primary-700"
          >
            {{ actionLabel }}
          </RouterLink>
        </div>
      </nav>
    </header>

    <main class="mx-auto max-w-6xl px-4 py-8 sm:px-6 lg:py-12">
      <details class="mb-8 rounded-lg border border-gray-200 bg-gray-50 px-4 py-3 lg:hidden dark:border-dark-700 dark:bg-dark-900">
        <summary class="cursor-pointer text-sm font-bold">本页目录</summary>
        <nav data-testid="guide-toc-mobile" aria-label="用户指南移动目录" class="mt-3 border-t border-gray-200 pt-3 dark:border-dark-700">
          <a
            v-for="item in tableOfContents"
            :key="`mobile-${item.id}`"
            :href="`#${item.id}`"
            class="block py-1.5 text-sm text-gray-600 hover:text-primary-700 dark:text-dark-300 dark:hover:text-primary-400"
            :class="item.level === 3 ? 'pl-4' : 'font-semibold'"
          >
            {{ item.text }}
          </a>
        </nav>
      </details>

      <div class="grid items-start gap-12 lg:grid-cols-[220px_minmax(0,1fr)]">
        <aside class="sticky top-24 hidden lg:block">
          <p class="mb-3 text-xs font-bold uppercase text-gray-500 dark:text-dark-400">本页目录</p>
          <nav data-testid="guide-toc" aria-label="用户指南目录" class="border-l border-gray-200 dark:border-dark-700">
            <a
              v-for="item in tableOfContents"
              :key="item.id"
              :href="`#${item.id}`"
              class="block border-l-2 border-transparent py-1.5 text-sm text-gray-600 hover:border-primary-500 hover:text-primary-700 dark:text-dark-300 dark:hover:text-primary-400"
              :class="item.level === 3 ? 'pl-6' : 'pl-4 font-semibold'"
            >
              {{ item.text }}
            </a>
          </nav>
        </aside>

        <article data-testid="user-guide-content" class="user-guide-content min-w-0" v-html="renderedGuide"></article>
      </div>
    </main>

    <footer class="border-t border-gray-200 bg-gray-50 dark:border-dark-800 dark:bg-dark-900/60">
      <div class="mx-auto flex min-h-[76px] max-w-6xl items-center justify-between gap-4 px-4 py-4 text-sm text-gray-500 sm:px-6 dark:text-dark-400">
        <span>&copy; {{ currentYear }} {{ siteName }}</span>
        <RouterLink to="/home" class="font-semibold hover:text-primary-700 dark:hover:text-primary-400">返回首页</RouterLink>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { sanitizeUrl } from '@/utils/url'
import userGuideMarkdown from '@/content/user-guide.md?raw'

interface TableOfContentsItem {
  id: string
  text: string
  level: number
}

const appStore = useAppStore()
const authStore = useAuthStore()

const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(
  appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '',
  { allowRelative: true, allowDataUrl: true },
))
const actionTarget = computed(() => {
  if (!authStore.isAuthenticated) {
    return { path: '/login', query: { redirect: '/docs/user-guide' } }
  }
  return authStore.isAdmin ? '/admin/dashboard' : '/dashboard'
})
const actionLabel = computed(() => authStore.isAuthenticated ? '进入控制台' : '登录')
const currentYear = new Date().getFullYear()

function createHeadingId(text: string, index: number): string {
  const normalized = text
    .trim()
    .toLowerCase()
    .replace(/\s+/g, '-')
    .replace(/[^a-z0-9\u3400-\u9fff-]/g, '')
  return normalized || `section-${index + 1}`
}

function renderGuide(markdown: string): { html: string; headings: TableOfContentsItem[] } {
  const sanitizedHtml = DOMPurify.sanitize(marked.parse(markdown, { breaks: true, gfm: true }) as string)
  const documentNode = new DOMParser().parseFromString(sanitizedHtml, 'text/html')
  const headings: TableOfContentsItem[] = []
  const usedIds = new Map<string, number>()

  documentNode.querySelectorAll('h1, h2, h3').forEach((heading, index) => {
    const text = heading.textContent?.trim() || ''
    const baseId = createHeadingId(text, index)
    const occurrence = usedIds.get(baseId) || 0
    const id = occurrence === 0 ? baseId : `${baseId}-${occurrence + 1}`
    usedIds.set(baseId, occurrence + 1)
    heading.id = id

    if (heading.tagName !== 'H1') {
      headings.push({ id, text, level: Number(heading.tagName.slice(1)) })
    }
  })

  return { html: documentNode.body.innerHTML, headings }
}

const guide = renderGuide(userGuideMarkdown)
const renderedGuide = guide.html
const tableOfContents = guide.headings

onMounted(() => {
  void appStore.fetchPublicSettings()
})
</script>

<style scoped>
.user-guide-content {
  line-height: 1.8;
  overflow-wrap: anywhere;
}

.user-guide-content :deep(h1) {
  @apply mb-5 text-3xl font-extrabold text-gray-950 sm:text-4xl dark:text-white;
  scroll-margin-top: 6rem;
}

.user-guide-content :deep(h1 + p) {
  @apply text-lg leading-8 text-gray-600 dark:text-dark-300;
}

.user-guide-content :deep(h2) {
  @apply mb-4 mt-12 border-b border-gray-200 pb-3 text-2xl font-bold text-gray-950 dark:border-dark-700 dark:text-white;
  scroll-margin-top: 6rem;
}

.user-guide-content :deep(h3) {
  @apply mb-3 mt-8 text-lg font-bold text-gray-900 dark:text-white;
  scroll-margin-top: 6rem;
}

.user-guide-content :deep(p) {
  @apply mb-4 text-gray-700 dark:text-dark-200;
}

.user-guide-content :deep(ul) {
  @apply mb-5 list-disc space-y-1 pl-6 text-gray-700 dark:text-dark-200;
}

.user-guide-content :deep(ol) {
  @apply mb-5 list-decimal space-y-1 pl-6 text-gray-700 dark:text-dark-200;
}

.user-guide-content :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-sm dark:bg-dark-800;
}

.user-guide-content :deep(pre) {
  @apply my-5 overflow-x-auto rounded-lg bg-gray-950 p-4 text-sm leading-6 text-gray-100;
}

.user-guide-content :deep(pre code) {
  @apply bg-transparent p-0 text-inherit;
}

.user-guide-content :deep(table) {
  @apply my-6 block w-full overflow-x-auto border-collapse text-sm;
}

.user-guide-content :deep(th) {
  @apply border border-gray-300 bg-gray-50 px-3 py-2 text-left font-semibold dark:border-dark-600 dark:bg-dark-800;
}

.user-guide-content :deep(td) {
  @apply border border-gray-300 px-3 py-2 align-top text-gray-700 dark:border-dark-600 dark:text-dark-200;
}
</style>
