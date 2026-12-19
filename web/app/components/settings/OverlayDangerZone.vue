<script setup lang="ts">
const props = defineProps<{
  open: boolean
  configured: boolean
  loading: boolean
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  confirm: []
}>()

const confirmText = ref('')

const isOpen = computed({
  get: () => props.open,
  set: value => emit('update:open', value)
})

const canConfirm = computed(() => confirmText.value.trim() === 'DELETE' && !props.loading)

watch(isOpen, (value) => {
  if (!value) confirmText.value = ''
})
</script>

<template>
  <section class="rounded-xl border border-error/30 bg-elevated/50">
    <header class="border-b border-default p-4 sm:p-5">
      <h2 class="text-sm font-semibold text-highlighted">危险操作</h2>
      <p class="mt-1 text-xs text-muted">删除 SQLite 中的全部配置覆盖，回退到配置文件值，需要重启服务生效。</p>
    </header>
    <div class="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
      <div class="min-w-0">
        <p class="text-sm font-medium text-default">删除全部配置覆盖</p>
        <p class="mt-1 text-xs text-muted">{{ configured ? '当前数据库中存在覆盖值。' : '当前没有数据库覆盖值。' }}</p>
      </div>
      <UButton color="error" variant="soft" icon="i-lucide-trash-2" class="min-h-10 shrink-0" @click="isOpen = true">
        删除覆盖
      </UButton>
    </div>
  </section>

  <UModal
    v-model:open="isOpen"
    title="删除全部配置覆盖"
    description="该操作会清除数据库中保存的所有覆盖项，服务重启后回退到配置文件值。"
  >
    <template #body>
      <div class="space-y-4">
        <p class="text-sm text-muted">
          请输入 <span class="font-mono font-semibold text-highlighted">DELETE</span> 确认操作。
        </p>
        <UInput v-model="confirmText" placeholder="DELETE" class="h-10 w-full font-mono" autocomplete="off" />
      </div>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton color="neutral" variant="ghost" :disabled="loading" @click="isOpen = false">
          取消
        </UButton>
        <UButton color="error" :disabled="!canConfirm" :loading="loading" @click="emit('confirm')">
          确认删除
        </UButton>
      </div>
    </template>
  </UModal>
</template>
