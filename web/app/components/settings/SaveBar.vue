<script setup lang="ts">
withDefaults(defineProps<{
  count: number
  saving: boolean
  hint?: string
  discardLabel?: string
}>(), {
  hint: '保存后需重启服务生效',
  discardLabel: '重置'
})

const emit = defineEmits<{
  save: []
  discard: []
}>()
</script>

<template>
  <div class="sticky bottom-0 z-30 -mx-4 -mb-4 border-t border-default bg-default pb-[env(safe-area-inset-bottom)] sm:-mx-6 sm:-mb-6 lg:-mx-8 lg:-mb-8">
    <div class="flex max-w-6xl flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6 lg:px-8">
      <p class="text-sm text-default">
        <span class="font-semibold text-highlighted">{{ count }}</span> 项未保存
        <span class="ml-2 hidden text-xs text-muted sm:inline">{{ hint }}</span>
      </p>
      <div class="flex items-center gap-2">
        <UButton
          color="neutral"
          variant="ghost"
          :disabled="saving"
          class="min-h-11 flex-1 justify-center sm:flex-none"
          @click="emit('discard')"
        >
          {{ discardLabel }}
        </UButton>
        <UButton
          color="primary"
          icon="i-lucide-save"
          :loading="saving"
          class="min-h-11 flex-1 justify-center sm:flex-none"
          @click="emit('save')"
        >
          保存
        </UButton>
      </div>
    </div>
  </div>
</template>
