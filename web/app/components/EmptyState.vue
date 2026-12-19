<script setup lang="ts">
withDefaults(defineProps<{
  title?: string
  description?: string
  icon?: string
}>(), {
  title: '暂无数据',
  description: '没有找到匹配的记录',
  icon: 'i-lucide-inbox'
})
</script>

<template>
  <div class="flex flex-col items-center justify-center p-8 text-center text-muted">
    <div class="mb-3 rounded-lg bg-muted p-3">
      <UIcon :name="icon" class="size-6 text-muted" />
    </div>
    <h3 class="text-sm font-semibold text-highlighted">{{ title }}</h3>
    <p class="mt-1 max-w-sm text-xs text-muted">{{ description }}</p>
    <div v-if="$slots.action" class="mt-4">
      <slot name="action" />
    </div>
  </div>
</template>
