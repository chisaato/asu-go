<script setup lang="ts">
import type { DurationUnit } from '~/utils/settings'
import { plainNumberFormat } from '~/utils/format'
import { DURATION_UNITS, formatDuration, parseDuration, toGoDuration } from '~/utils/settings'

const props = defineProps<{
  id?: string
  modelValue: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const amount = ref<number | undefined>()
const unit = ref<DurationUnit>('m')

// 从 Go duration 反解成「数值 + 单位」；用户正在输入时若语义未变则保留原样，避免单位跳变。
watch(() => props.modelValue, (value) => {
  const current = toGoDuration(amount.value ?? 0, unit.value)
  if (current === value) return
  const ms = parseDuration(value)
  if (ms === null) {
    if (!value) {
      amount.value = undefined
      unit.value = 'm'
    }
    return
  }
  const parts = formatDuration(ms)
  amount.value = parts.amount
  unit.value = parts.unit
}, { immediate: true })

function commit(value: number | undefined) {
  amount.value = value ?? undefined
  if (amount.value === undefined) emit('update:modelValue', '')
  else emit('update:modelValue', toGoDuration(amount.value, unit.value))
}

function changeUnit(value: unknown) {
  const next = DURATION_UNITS.find(item => item.value === value)
  if (!next) return
  unit.value = next.value
  if (amount.value !== undefined) emit('update:modelValue', toGoDuration(amount.value, unit.value))
}
</script>

<template>
  <div class="grid grid-cols-[minmax(0,1fr)_7rem] gap-2">
    <UInputNumber
      :id="id"
      :model-value="amount"
      :min="0"
      :format-options="plainNumberFormat"
      :increment="false"
      :decrement="false"
      placeholder="0"
      class="h-11 w-full font-mono tabular-nums sm:h-10"
      @update:model-value="commit"
    />
    <USelect
      :model-value="unit"
      :items="[...DURATION_UNITS]"
      size="lg"
      class="h-11 w-full sm:h-10"
      @update:model-value="changeUnit"
    />
  </div>
</template>
