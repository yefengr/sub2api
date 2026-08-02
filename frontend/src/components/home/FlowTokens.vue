<template>
  <div class="flex flex-col items-center justify-center gap-2 md:flex-row md:gap-4">
    <span class="shrink-0 text-xs font-bold text-gray-500 dark:text-dark-400">{{ label }}</span>
    <div class="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:justify-center">
      <span
        v-for="item in items"
        :key="item.label"
        class="inline-flex min-h-11 min-w-0 items-center gap-2 rounded-lg border border-gray-200 bg-white px-2 py-1 text-xs font-semibold text-gray-700 shadow-sm dark:border-dark-700 dark:bg-dark-900 dark:text-dark-200"
      >
        <span
          class="grid h-7 w-7 shrink-0 place-items-center rounded-md text-[9px] font-extrabold ring-1 ring-black/5 dark:ring-white/10"
          :class="item.colorClass"
        >
          {{ item.mark }}
        </span>
        <span class="min-w-0 truncate">{{ item.label }}</span>
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
export interface FlowTokenItem {
  label: string
  mark: string
  colorClass: string
}

defineProps<{
  label: string
  items: FlowTokenItem[]
}>()
</script>
