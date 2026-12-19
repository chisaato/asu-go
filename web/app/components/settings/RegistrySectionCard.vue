<script setup lang="ts">
import type { RegistryField, RegistrySection, RegistrySecretEdits } from '~/utils/registry'
import { registrySectionHint, registrySectionIcon } from '~/utils/registry'
import { hasPath } from '~/utils/settings'

const props = defineProps<{
  section: RegistrySection
  values: Record<string, unknown>
  draft: Record<string, unknown>
  effective: Record<string, unknown>
  defaults: Record<string, unknown>
  secretsSet: Record<string, boolean>
  secretEdits: RegistrySecretEdits
  dirtySet: Set<string>
  invalid: Record<string, string>
}>()

const emit = defineEmits<{
  update: [key: string, value: unknown]
  reset: [key: string]
  secret: [key: string, value: string]
  clearSecret: [key: string]
  undoSecret: [key: string]
}>()

interface FieldGroup {
  title?: string
  fields: RegistryField[]
}

const groups = computed<FieldGroup[]>(() => {
  const result: FieldGroup[] = []
  for (const field of props.section.fields) {
    const title = field.group?.trim() || undefined
    let group = result.find(item => item.title === title)
    if (!group) {
      group = { title, fields: [] }
      result.push(group)
    }
    group.fields.push(field)
  }
  return result
})

const overrideCount = computed(() => props.section.fields.filter(field =>
  hasPath(props.values, field.key) || props.secretsSet[field.key]
).length)

const dirtyCount = computed(() => props.section.fields.filter(field => props.dirtySet.has(field.key)).length)

const hint = computed(() => registrySectionHint(props.section.id))

function draftValue(key: string) {
  return hasPath(props.draft, key) ? props.draft[key] : undefined
}

function effectiveValue(key: string) {
  return hasPath(props.effective, key) ? props.effective[key] : undefined
}

function defaultValue(key: string) {
  return hasPath(props.defaults, key) ? props.defaults[key] : undefined
}
</script>

<template>
  <section :id="section.id" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
    <header class="flex items-start gap-3 border-b border-default p-4 sm:p-5">
      <div class="rounded-md bg-muted p-2 text-muted">
        <UIcon :name="registrySectionIcon(section.id)" class="size-4" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-sm font-semibold text-highlighted">{{ section.title }}</h2>
          <UBadge v-if="overrideCount" color="neutral" variant="subtle" size="sm" class="rounded-md">
            {{ overrideCount }} 项已覆盖
          </UBadge>
          <UBadge v-if="dirtyCount" color="warning" variant="subtle" size="sm" class="rounded-md">
            {{ dirtyCount }} 项未保存
          </UBadge>
        </div>
        <p v-if="hint" class="mt-1 text-xs text-muted">{{ hint }}</p>
      </div>
    </header>

    <div class="divide-y divide-default">
      <template v-for="(group, index) in groups" :key="group.title ?? index">
        <div v-if="group.title" class="bg-muted/40 px-4 py-2 sm:px-5">
          <h3 class="text-xs font-semibold text-muted">{{ group.title }}</h3>
        </div>
        <SettingsRegistryField
          v-for="field in group.fields"
          :key="field.key"
          :field="field"
          :draft-value="draftValue(field.key)"
          :effective-value="effectiveValue(field.key)"
          :default-value="defaultValue(field.key)"
          :stored="hasPath(values, field.key)"
          :stored-value="values[field.key]"
          :secret-set="Boolean(secretsSet[field.key])"
          :secret-edit="secretEdits[field.key]"
          :dirty="dirtySet.has(field.key)"
          :invalid="invalid[field.key]"
          @update="(key, value) => emit('update', key, value)"
          @reset="key => emit('reset', key)"
          @secret="(key, value) => emit('secret', key, value)"
          @clear-secret="key => emit('clearSecret', key)"
          @undo-secret="key => emit('undoSecret', key)"
        />
      </template>
    </div>
  </section>
</template>
