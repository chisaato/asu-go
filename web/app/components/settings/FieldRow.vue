<script setup lang="ts">
import type { OverlayField } from '~/utils/settings'
import { formatSettingValue } from '~/utils/settings'

const props = defineProps<{
  field: OverlayField
  draftValue: unknown
  effectiveValue: unknown
  overridden: boolean
  dirty: boolean
  secretSet: boolean
  error?: string
}>()

const emit = defineEmits<{
  update: [path: string, value: unknown]
  reset: [path: string]
}>()

const controlId = computed(() => `setting-${props.field.path.replace(/\./g, '-')}`)

const hasDraft = computed(() => props.draftValue !== undefined)

// 三态：未覆盖时展示生效值，一旦编辑就写入 draft 成为显式覆盖。
const currentValue = computed(() => hasDraft.value ? props.draftValue : props.effectiveValue)

const textValue = computed(() => {
  const value = currentValue.value
  if (value === undefined || value === null) return ''
  return typeof value === 'string' ? value : String(value)
})

const boolValue = computed(() => Boolean(currentValue.value))

const numberValue = computed<number | undefined>(() => {
  const value = currentValue.value
  if (value === undefined || value === null || value === '') return undefined
  const num = Number(value)
  return Number.isFinite(num) ? num : undefined
})

const listValue = computed<string[]>(() => {
  const value = currentValue.value
  return Array.isArray(value) ? value.map(String) : []
})

const selectValue = computed(() => {
  const value = currentValue.value
  return value === undefined || value === null ? undefined : String(value)
})

const overrideBadge = computed(() => props.overridden || (props.field.type === 'secret' && props.secretSet))
const canReset = computed(() => hasDraft.value || props.overridden)

const effectiveLabel = computed(() => {
  if (props.field.type === 'secret') return props.secretSet ? '已设置' : '未设置'
  return formatSettingValue(props.field, props.effectiveValue)
})

const MANAGED_LABELS: Record<string, string> = { 'job-timeout': '构建超时' }

const managedLabel = computed(() => {
  const raw = props.field.managed_by ?? ''
  return MANAGED_LABELS[raw] ?? (raw.includes('.') || raw === '' ? '其他设置' : raw)
})

const managedAnchor = computed(() => {
  const raw = props.field.managed_by ?? ''
  return raw.includes('.') || raw === '' ? 'job-timeout' : raw
})

const secretPlaceholder = computed(() => props.secretSet ? '已设置，留空保持不变' : '未设置')
</script>

<template>
  <div :data-field-path="field.path" class="p-4 sm:p-5 sm:grid sm:grid-cols-[14rem_minmax(0,1fr)] sm:gap-6">
    <div class="min-w-0">
      <div class="flex flex-wrap items-center gap-2">
        <label :for="controlId" class="text-sm font-medium text-default">{{ field.label }}</label>
        <UBadge v-if="overrideBadge" color="neutral" variant="subtle" size="sm" class="rounded-md">
          数据库覆盖
        </UBadge>
        <UBadge v-if="dirty" color="warning" variant="subtle" size="sm" class="rounded-md">
          未保存
        </UBadge>
      </div>
      <p v-if="field.description" class="mt-1 text-xs text-muted">{{ field.description }}</p>
    </div>

    <div class="mt-2 min-w-0 space-y-2 sm:mt-0">
      <template v-if="field.managed_by">
        <div class="flex flex-col gap-1 rounded-lg bg-muted/40 px-3 py-2 text-xs text-muted sm:flex-row sm:items-center sm:justify-between">
          <span>该字段由「{{ managedLabel }}」卡片管理，不在此处编辑。</span>
          <a :href="`#${managedAnchor}`" class="inline-flex items-center gap-1 font-medium text-highlighted underline underline-offset-4">
            前往「{{ managedLabel }}」
            <UIcon name="i-lucide-arrow-up-right" class="size-3.5" />
          </a>
        </div>
      </template>

      <template v-else>
        <div v-if="field.type === 'bool'" class="flex items-center gap-3">
          <USwitch :id="controlId" :model-value="boolValue" size="lg" @update:model-value="value => emit('update', field.path, Boolean(value))" />
          <span class="text-sm text-default">{{ boolValue ? '开启' : '关闭' }}</span>
          <UBadge v-if="!overridden && !hasDraft" color="neutral" variant="subtle" size="sm" class="rounded-md">默认</UBadge>
        </div>

        <USelect
          v-else-if="field.type === 'select'"
          :id="controlId"
          :model-value="selectValue"
          :items="field.options ?? []"
          placeholder="未设置"
          size="lg"
          class="h-10 w-full"
          @update:model-value="value => emit('update', field.path, value)"
        />

        <div v-else-if="field.type === 'int' || field.type === 'float'" class="flex items-center gap-2">
          <UInputNumber
            :id="controlId"
            :model-value="numberValue"
            :min="field.min"
            :max="field.max"
            :step="field.type === 'float' ? 0.1 : 1"
            :increment="false"
            :decrement="false"
            class="h-10 w-full font-mono tabular-nums"
            @update:model-value="value => emit('update', field.path, value)"
          />
          <span v-if="field.unit" class="shrink-0 text-xs text-muted">{{ field.unit }}</span>
        </div>

        <SettingsDurationInput
          v-else-if="field.type === 'duration'"
          :id="controlId"
          :model-value="textValue"
          @update:model-value="value => emit('update', field.path, value)"
        />

        <UInputTags
          v-else-if="field.type === 'string_list'"
          :id="controlId"
          :model-value="listValue"
          :add-on-blur="true"
          placeholder="输入后回车添加"
          class="min-h-10 w-full"
          @update:model-value="value => emit('update', field.path, value)"
        />

        <SettingsMirrorListInput
          v-else-if="field.type === 'mirror_list'"
          :model-value="currentValue"
          @update:model-value="value => emit('update', field.path, value)"
        />

        <UTextarea
          v-else-if="field.type === 'text'"
          :id="controlId"
          :model-value="textValue"
          :rows="4"
          class="w-full"
          @update:model-value="value => emit('update', field.path, value)"
        />

        <UInput
          v-else
          :id="controlId"
          :model-value="textValue"
          :type="field.type === 'secret' ? 'password' : 'text'"
          :placeholder="field.type === 'secret' ? secretPlaceholder : '未设置'"
          :class="['h-10 w-full', field.type === 'path' ? 'font-mono' : '']"
          autocomplete="off"
          @update:model-value="value => emit('update', field.path, String(value))"
        />
      </template>

      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <p v-if="overrideBadge || dirty || field.type === 'secret'" class="text-xs text-muted">
          当前生效值：<span class="font-mono text-default">{{ effectiveLabel }}</span>
        </p>
        <UButton
          v-if="canReset && !field.managed_by"
          color="neutral"
          variant="ghost"
          size="xs"
          icon="i-lucide-rotate-ccw"
          class="h-8"
          @click="emit('reset', field.path)"
        >
          恢复继承
        </UButton>
      </div>

      <p v-if="error" class="text-xs text-error">{{ error }}</p>
    </div>
  </div>
</template>
