<script setup lang="ts">
const props = withDefaults(defineProps<{
  open: boolean
  title: string
  description?: string
  danger?: boolean
  confirmText?: string
  cancelText?: string
  items?: string[]
  loading?: boolean
}>(), {
  description: '',
  danger: true,
  confirmText: '确认执行',
  cancelText: '取消',
  items: () => [],
  loading: false
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  confirm: []
  cancel: []
}>()

const isOpen = computed({
  get: () => props.open,
  set: (val) => emit('update:open', val)
})

function handleConfirm() {
  emit('confirm')
}

function handleCancel() {
  isOpen.value = false
  emit('cancel')
}
</script>

<template>
  <UModal v-model:open="isOpen" :title="props.title" :description="props.description">
    <template #body>
      <div v-if="props.items && props.items.length > 0" class="max-h-48 overflow-y-auto rounded-md bg-muted/40 p-3">
        <p class="mb-2 text-xs font-medium text-muted">将影响以下项目：</p>
        <ul class="space-y-1 font-mono text-xs text-default">
          <li v-for="(item, index) in props.items" :key="index" class="truncate">
            • {{ item }}
          </li>
        </ul>
      </div>
    </template>

    <template #footer>
      <div class="flex w-full items-center justify-end gap-2">
        <UButton color="neutral" variant="ghost" :disabled="props.loading" class="min-h-11 sm:min-h-10" @click="handleCancel">
          {{ props.cancelText }}
        </UButton>
        <UButton :color="props.danger ? 'error' : 'primary'" :loading="props.loading" class="min-h-11 sm:min-h-10" @click="handleConfirm">
          {{ props.confirmText }}
        </UButton>
      </div>
    </template>
  </UModal>
</template>
