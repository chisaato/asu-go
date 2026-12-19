<script setup lang="ts">
import type { OverlayField, OverlaySection } from '~/utils/settings'
import { getPath, hasPath } from '~/utils/settings'

const props = defineProps<{
  section: OverlaySection
  values: Record<string, unknown>
  draft: Record<string, unknown>
  effective: Record<string, unknown>
  secretsSet: string[]
  dirtyPaths: string[]
  errors: Record<string, string>
}>()

const emit = defineEmits<{
  update: [path: string, value: unknown]
  reset: [path: string]
}>()

interface FieldGroup {
  title?: string
  fields: OverlayField[]
}

const dirtySet = computed(() => new Set(props.dirtyPaths))
const secretSet = computed(() => new Set(props.secretsSet))
const fieldPaths = computed(() => new Set(props.section.fields.map(field => field.path)))

const overrideCount = computed(() => props.section.fields.filter(field =>
  hasPath(props.values, field.path) || secretSet.value.has(field.path)
).length)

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

// 不属于任何字段的校验错误按分区前缀归到分区顶部。
const sectionErrors = computed(() => Object.entries(props.errors).filter(([path]) =>
  !fieldPaths.value.has(path) && (path === props.section.id || path.startsWith(`${props.section.id}.`))
))

function draftValue(path: string) {
  return getPath(props.draft, path)
}

function effectiveValue(path: string) {
  return getPath(props.effective, path)
}
</script>

<template>
  <section :id="section.id" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
    <header class="flex items-start gap-3 border-b border-default p-4 sm:p-5">
      <div class="rounded-md bg-muted p-2 text-muted">
        <UIcon :name="section.icon || 'i-lucide-sliders-horizontal'" class="size-4" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-sm font-semibold text-highlighted">{{ section.label }}</h2>
          <UBadge v-if="overrideCount" color="neutral" variant="subtle" size="sm" class="rounded-md">
            {{ overrideCount }} 项覆盖
          </UBadge>
        </div>
        <p v-if="section.description" class="mt-1 text-xs text-muted">{{ section.description }}</p>
      </div>
    </header>

    <div v-if="sectionErrors.length" class="space-y-1 border-b border-default px-4 py-3 sm:px-5">
      <p v-for="[path, message] in sectionErrors" :key="path" class="text-xs text-error">{{ message }}</p>
    </div>

    <div class="divide-y divide-default">
      <template v-for="(group, index) in groups" :key="group.title ?? index">
        <div v-if="group.title" class="bg-muted/40 px-4 py-2 sm:px-5">
          <h3 class="text-xs font-semibold text-muted">{{ group.title }}</h3>
        </div>
        <SettingsFieldRow
          v-for="field in group.fields"
          :key="field.path"
          :field="field"
          :draft-value="draftValue(field.path)"
          :effective-value="effectiveValue(field.path)"
          :overridden="hasPath(values, field.path)"
          :dirty="dirtySet.has(field.path)"
          :secret-set="secretSet.has(field.path)"
          :error="errors[field.path]"
          @update="(path, value) => emit('update', path, value)"
          @reset="path => emit('reset', path)"
        />
      </template>
    </div>
  </section>
</template>
