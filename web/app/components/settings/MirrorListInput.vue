<script setup lang="ts">
import type { MirrorEntry } from '~/utils/settings'
import { normalizeMirrors } from '~/utils/settings'

const props = defineProps<{ modelValue: unknown }>()

const emit = defineEmits<{
  'update:modelValue': [value: MirrorEntry[]]
}>()

const rows = ref<MirrorEntry[]>(normalizeMirrors(props.modelValue))
let lastEmitted = ''

watch(() => props.modelValue, (value) => {
  const next = normalizeMirrors(value)
  if (JSON.stringify(next) === lastEmitted) return
  rows.value = next
})

function commit() {
  const payload = rows.value.map(row => ({ from: row.from, to: row.to }))
  lastEmitted = JSON.stringify(payload)
  emit('update:modelValue', payload)
}

function addRow() {
  rows.value.push({ from: '', to: '' })
}

function removeRow(index: number) {
  rows.value.splice(index, 1)
  commit()
}
</script>

<template>
  <div class="space-y-2">
    <div v-for="(row, index) in rows" :key="index" class="grid grid-cols-1 gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]">
      <UInput
        v-model="row.from"
        placeholder="源前缀，以 / 结尾，如 https://downloads.openwrt.org/"
        class="h-11 w-full font-mono text-xs sm:h-10"
        @update:model-value="commit"
      />
      <UInput
        v-model="row.to"
        placeholder="镜像前缀，以 / 结尾，如 https://mirror.example.org/"
        class="h-11 w-full font-mono text-xs sm:h-10"
        @update:model-value="commit"
      />
      <UButton
        color="neutral"
        variant="ghost"
        icon="i-lucide-trash-2"
        aria-label="删除该镜像"
        class="h-11 justify-self-start sm:h-10 sm:justify-self-auto"
        @click="removeRow(index)"
      />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <UButton color="neutral" variant="outline" size="sm" icon="i-lucide-plus" class="min-h-11 sm:min-h-8" @click="addRow">
        添加镜像
      </UButton>
      <span class="text-xs text-muted">源与镜像前缀都应以 / 结尾。</span>
    </div>
  </div>
</template>
