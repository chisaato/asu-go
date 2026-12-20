<script setup lang="ts">
import type { MirrorEntry } from '~/utils/settings'
import { addMirrorPreset, findMirrorPreset, groupMirrorPresets, mirrorDistroLabel } from '~/utils/mirrorPresets'
import { normalizeMirrors } from '~/utils/settings'

const props = defineProps<{ modelValue: unknown }>()

const emit = defineEmits<{
  'update:modelValue': [value: MirrorEntry[]]
}>()

const rows = ref<MirrorEntry[]>(normalizeMirrors(props.modelValue))
let lastEmitted = ''

// 模板下拉只负责填值：选中后追加具体的 from/to 规则，保存的仍是具体规则。
const presetChoice = ref<string | undefined>()
const presetNotice = ref('')
const presetNoticeTone = ref<'success' | 'warning'>('success')
let noticeTimer: ReturnType<typeof setTimeout> | undefined

const presetItems = computed(() => groupMirrorPresets().map(group => [
  { type: 'label', label: group.site },
  ...group.presets.map(preset => ({ value: preset.id, label: mirrorDistroLabel(preset.distro) }))
]))

function showNotice(message: string, tone: 'success' | 'warning') {
  presetNotice.value = message
  presetNoticeTone.value = tone
  if (noticeTimer) clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => { presetNotice.value = '' }, 3000)
}

function applyPreset(value: unknown) {
  presetChoice.value = undefined
  const preset = findMirrorPreset(String(value))
  if (!preset) return
  const result = addMirrorPreset(rows.value, preset)
  if (!result.added) {
    showNotice('相同规则已存在，未重复添加。', 'warning')
    return
  }
  rows.value = result.rows
  commit()
  showNotice(`已添加 ${preset.site} · ${mirrorDistroLabel(preset.distro)} 模板。`, 'success')
}

onBeforeUnmount(() => {
  if (noticeTimer) clearTimeout(noticeTimer)
})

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
    <div class="flex flex-col gap-2">
      <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
        <USelect
          :model-value="presetChoice"
          :items="presetItems"
          placeholder="从镜像站模板添加…"
          icon="i-lucide-bookmark-plus"
          size="lg"
          class="h-11 w-full sm:h-10 sm:w-64"
          @update:model-value="applyPreset"
        />
        <UButton color="neutral" variant="soft" size="sm" icon="i-lucide-plus" class="min-h-11 sm:min-h-8" @click="addRow">
          添加镜像
        </UButton>
      </div>
      <p v-if="presetNotice" class="text-xs" :class="presetNoticeTone === 'warning' ? 'text-warning' : 'text-success'">
        {{ presetNotice }}
      </p>
      <p class="text-xs text-muted">模板只负责填值，保存的是具体的前缀替换规则；源与镜像前缀都应以 / 结尾。</p>
    </div>
  </div>
</template>
