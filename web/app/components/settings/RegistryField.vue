<script setup lang="ts">
import type { RegistryField, RegistrySecretEdit } from '~/utils/registry'
import { plainNumberFormat } from '~/utils/format'
import { formatRegistryValue, secretPlaceholder, secretSummary, stageMeta } from '~/utils/registry'

const props = defineProps<{
  field: RegistryField
  draftValue: unknown
  effectiveValue: unknown
  defaultValue: unknown
  stored: boolean
  storedValue: unknown
  secretSet: boolean
  secretEdit?: RegistrySecretEdit
  dirty: boolean
  invalid?: string
}>()

const emit = defineEmits<{
  update: [key: string, value: unknown]
  reset: [key: string]
  secret: [key: string, value: string]
  clearSecret: [key: string]
  undoSecret: [key: string]
}>()

const controlId = computed(() => `registry-${props.field.key.replace(/\./g, '-')}`)
const stage = computed(() => stageMeta(props.field.stage))
const hasDraft = computed(() => props.draftValue !== undefined)
const overridden = computed(() => hasDraft.value || props.secretSet)
const currentValue = computed(() => hasDraft.value ? props.draftValue : props.effectiveValue)

// 已存储但被移出草稿：保存后会作为 reset 回退默认值。
const resetPending = computed(() => !props.field.secret && props.stored && !hasDraft.value)

// 待恢复默认时控件直接展示默认值，避免看起来「重置没生效」。
const displayValue = computed(() => resetPending.value ? props.defaultValue : currentValue.value)

const textValue = computed(() => {
  const value = displayValue.value
  if (value === undefined || value === null) return ''
  return typeof value === 'string' ? value : String(value)
})

const boolValue = computed(() => Boolean(displayValue.value ?? props.defaultValue))

const numberValue = computed<number | undefined>(() => {
  const value = displayValue.value
  if (value === undefined || value === null || value === '') return undefined
  const num = Number(value)
  return Number.isFinite(num) ? num : undefined
})

const listValue = computed<string[]>(() => {
  const value = displayValue.value
  return Array.isArray(value) ? value.map(String) : []
})

const selectValue = computed(() => {
  const value = displayValue.value
  return value === undefined || value === null ? undefined : String(value)
})

const defaultLabel = computed(() => formatRegistryValue(props.field, props.defaultValue))
const currentLabel = computed(() => formatRegistryValue(props.field, currentValue.value))

const secretText = computed(() => props.secretEdit?.value ?? '')
const secretCleared = computed(() => props.secretEdit?.clear === true)
const secretEdited = computed(() => secretCleared.value || secretText.value.trim() !== '')
const secretState = computed(() => secretSummary(props.secretSet, secretEdited.value))

// 清除按钮的语义：撤销清除 → 撤销未保存输入 → 清除已存储值。
const secretAction = computed<'undo-clear' | 'discard-input' | 'clear-stored' | null>(() => {
  if (secretCleared.value) return 'undo-clear'
  if (secretText.value) return 'discard-input'
  if (props.secretSet) return 'clear-stored'
  return null
})

const secretActionLabel = computed(() => {
  if (secretAction.value === 'undo-clear') return '撤销清除'
  if (secretAction.value === 'clear-stored') return '清除'
  return '撤销输入'
})

function handleSecretAction() {
  if (secretAction.value === 'clear-stored') emit('clearSecret', props.field.key)
  else emit('undoSecret', props.field.key)
}

function handleReset() {
  if (resetPending.value) emit('update', props.field.key, props.storedValue)
  else emit('reset', props.field.key)
}
</script>

<template>
  <div :data-field-key="field.key" class="p-4 sm:p-5">
    <div class="sm:grid sm:grid-cols-[15rem_minmax(0,1fr)] sm:gap-6">
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <label :for="controlId" class="text-sm font-medium text-default">{{ field.label }}</label>
          <UBadge :color="stage.color" variant="soft" size="sm" class="rounded-md">
            {{ stage.label }}
          </UBadge>
          <UBadge v-if="dirty" color="warning" variant="soft" size="sm" class="rounded-md">
            未保存
          </UBadge>
          <UBadge v-else-if="overridden" color="neutral" variant="soft" size="sm" class="rounded-md bg-muted">
            已覆盖
          </UBadge>
          <UBadge v-if="invalid" color="error" variant="soft" size="sm" class="rounded-md">
            存储值无效
          </UBadge>
        </div>
        <p v-if="field.description" class="mt-1 text-xs text-muted">{{ field.description }}</p>
        <p class="mt-1 font-mono text-[11px] text-dimmed">{{ field.key }}</p>
      </div>

      <div class="mt-3 min-w-0 space-y-2 sm:mt-0">
        <!-- secret：只回显是否已设置，留空表示不修改 -->
        <template v-if="field.secret">
          <div class="flex flex-col gap-2 sm:flex-row">
            <UInput
              :id="controlId"
              :model-value="secretText"
              type="password"
              :placeholder="secretPlaceholder(secretSet)"
              :disabled="secretCleared"
              class="h-11 w-full font-mono sm:h-10"
              autocomplete="new-password"
              @update:model-value="value => emit('secret', field.key, String(value))"
            />
            <UButton
              v-if="secretAction"
              color="neutral"
              variant="soft"
              :icon="secretAction === 'clear-stored' ? 'i-lucide-eraser' : 'i-lucide-undo-2'"
              class="min-h-11 shrink-0 sm:min-h-10"
              @click="handleSecretAction"
            >
              {{ secretActionLabel }}
            </UButton>
          </div>
          <p class="text-xs text-muted">
            状态：<span class="font-medium text-default">{{ secretState }}</span>
            <span v-if="secretCleared" class="text-warning"> · 保存后清除已存储的值</span>
            <span v-else class="text-dimmed"> · 留空表示不修改</span>
          </p>
        </template>

        <div v-else-if="field.kind === 'bool'" class="flex items-center gap-3">
          <USwitch
            :id="controlId"
            :model-value="boolValue"
            size="lg"
            @update:model-value="value => emit('update', field.key, Boolean(value))"
          />
          <span class="text-sm text-default">{{ boolValue ? '开启' : '关闭' }}</span>
        </div>

        <USelect
          v-else-if="field.options?.length"
          :id="controlId"
          :model-value="selectValue"
          :items="field.options ?? []"
          placeholder="使用默认值"
          size="lg"
          class="h-11 w-full sm:h-10"
          @update:model-value="value => emit('update', field.key, value)"
        />

        <div v-else-if="field.kind === 'int' || field.kind === 'float'" class="flex items-center gap-2">
          <UInputNumber
            :id="controlId"
            :model-value="numberValue"
            :min="field.min ?? undefined"
            :max="field.max ?? undefined"
            :step="field.kind === 'float' ? 0.1 : 1"
            :format-options="plainNumberFormat"
            :increment="false"
            :decrement="false"
            class="h-11 w-full font-mono tabular-nums sm:h-10"
            @update:model-value="value => value === undefined ? emit('reset', field.key) : emit('update', field.key, value)"
          />
          <span v-if="field.unit" class="shrink-0 text-xs text-muted">{{ field.unit }}</span>
        </div>

        <SettingsDurationInput
          v-else-if="field.kind === 'duration'"
          :id="controlId"
          :model-value="textValue"
          @update:model-value="value => value ? emit('update', field.key, value) : emit('reset', field.key)"
        />

        <UInputTags
          v-else-if="field.kind === 'string_list'"
          :id="controlId"
          :model-value="listValue"
          :add-on-blur="true"
          :ui="{ item: 'ring-0 bg-muted rounded-md' }"
          placeholder="输入后回车添加"
          class="min-h-11 w-full sm:min-h-10"
          @update:model-value="value => emit('update', field.key, value)"
        />

        <SettingsMirrorListInput
          v-else-if="field.kind === 'mirror_list'"
          :model-value="displayValue"
          @update:model-value="value => emit('update', field.key, value)"
        />

        <UInput
          v-else
          :id="controlId"
          :model-value="textValue"
          placeholder="未设置"
          class="h-11 w-full sm:h-10"
          autocomplete="off"
          @update:model-value="value => String(value) ? emit('update', field.key, String(value)) : emit('reset', field.key)"
        />

        <div v-if="!field.secret" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
          <span v-if="resetPending" class="inline-flex items-center gap-1">
            <UIcon name="i-lucide-rotate-ccw" class="size-3.5" />
            保存后恢复默认：<span class="font-mono text-default">{{ defaultLabel }}</span>
          </span>
          <template v-else>
            <span>默认：<span class="font-mono text-default">{{ defaultLabel }}</span></span>
            <span v-if="overridden || dirty">当前：<span class="font-mono text-default">{{ currentLabel }}</span></span>
          </template>
          <UButton
            v-if="hasDraft || dirty"
            color="neutral"
            variant="ghost"
            size="xs"
            :icon="resetPending ? 'i-lucide-undo-2' : 'i-lucide-rotate-ccw'"
            class="min-h-11 sm:min-h-9"
            @click="handleReset"
          >
            {{ resetPending ? '撤销恢复' : '恢复默认' }}
          </UButton>
        </div>

        <p v-if="invalid" class="text-xs text-error">{{ invalid }}</p>
      </div>
    </div>
  </div>
</template>
