<script setup lang="ts">
const props = withDefaults(defineProps<{
  modelValue: string[]
  defaultPackages?: string[]
  availablePackages?: string[]
}>(), {
  defaultPackages: () => [],
  availablePackages: () => []
})

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()

const inputVal = ref('')
const showDropdown = ref(false)

const customPackages = computed(() => {
  return props.modelValue.filter(p => !p.startsWith('-'))
})

const excludedPackages = computed(() => {
  return props.modelValue.filter(p => p.startsWith('-')).map(p => p.slice(1))
})

const suggestions = computed(() => {
  const query = inputVal.value.trim().toLowerCase()
  if (!query) return []
  return props.availablePackages
    .filter(p => p.toLowerCase().includes(query) && !props.modelValue.includes(p))
    .slice(0, 10)
})

function addPackage(pkgName: string) {
  const name = pkgName.trim()
  if (!name) return
  if (!props.modelValue.includes(name)) {
    emit('update:modelValue', [...props.modelValue, name])
  }
  inputVal.value = ''
  showDropdown.value = false
}

function removePackage(name: string) {
  emit('update:modelValue', props.modelValue.filter(p => p !== name && p !== `-${name}`))
}

function toggleExcludeDefault(pkg: string) {
  const isExcluded = excludedPackages.value.includes(pkg)
  if (isExcluded) {
    // 恢复包含：从 modelValue 中移除 -pkg
    emit('update:modelValue', props.modelValue.filter(p => p !== `-${pkg}`))
  } else {
    // 排除：添加 -pkg
    emit('update:modelValue', [...props.modelValue, `-${pkg}`])
  }
}

function handleKeyDown(e: KeyboardEvent) {
  if (e.key === 'Enter') {
    e.preventDefault()
    if (suggestions.value.length > 0 && showDropdown.value) {
      addPackage(suggestions.value[0])
    } else {
      addPackage(inputVal.value)
    }
  }
}
</script>

<template>
  <div class="space-y-4">
    <!-- 输入框与自动补全 -->
    <div class="relative">
      <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
        <UInput
          v-model="inputVal"
          placeholder="输入软件包名（回车添加，支持 -pkg 排除）..."
          icon="i-lucide-box"
          class="h-10 flex-1"
          @focus="showDropdown = true"
          @keydown="handleKeyDown"
        />
        <UButton color="primary" variant="soft" class="min-h-10 sm:min-h-0" @click="addPackage(inputVal)">
          添加
        </UButton>
      </div>

      <!-- 自动补全下拉 -->
      <div
        v-if="showDropdown && suggestions.length > 0"
        class="absolute left-0 right-0 top-full z-20 mt-1 max-h-48 overflow-y-auto rounded-lg border border-default bg-elevated p-1 text-xs shadow-lg"
      >
        <button
          v-for="s in suggestions"
          :key="s"
          type="button"
          class="flex min-h-10 w-full items-center justify-between rounded-md px-3 text-left transition-colors hover:bg-muted cursor-pointer"
          @click="addPackage(s)"
        >
          <span class="font-mono">{{ s }}</span>
          <UIcon name="i-lucide-plus" class="size-3.5 text-muted" />
        </button>
      </div>
    </div>

    <!-- 已添加的自定义包 -->
    <div v-if="customPackages.length > 0" class="space-y-2">
      <p class="text-xs font-medium text-muted">用户新增软件包：</p>
      <div class="flex flex-wrap gap-2">
        <UBadge
          v-for="pkg in customPackages"
          :key="pkg"
          color="neutral"
          variant="subtle"
          class="flex items-center gap-1 pr-1 font-mono text-xs"
        >
          <span>{{ pkg }}</span>
          <button type="button" class="cursor-pointer rounded-sm p-0.5 hover:text-error" @click="removePackage(pkg)">
            <UIcon name="i-lucide-x" class="size-3" />
          </button>
        </UBadge>
      </div>
    </div>

    <!-- 设备默认包列表（可点击剔除） -->
    <div v-if="defaultPackages.length > 0" class="space-y-2">
      <div class="flex items-center justify-between gap-2">
        <p class="text-xs font-medium text-muted">Profile 预设软件包（点击标签可剔除）：</p>
        <span class="shrink-0 text-[11px] font-mono text-muted">已剔除 {{ excludedPackages.length }} 个</span>
      </div>
      <div class="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto rounded-lg bg-muted/40 p-3">
        <button
          v-for="pkg in defaultPackages"
          :key="pkg"
          type="button"
          class="inline-flex min-h-7 items-center gap-1 rounded-md border px-2 font-mono text-xs transition-colors cursor-pointer"
          :class="[
            excludedPackages.includes(pkg)
              ? 'border-error/40 bg-error/10 text-error line-through'
              : 'border-default bg-elevated text-default hover:bg-muted'
          ]"
          :title="excludedPackages.includes(pkg) ? '点击恢复此包' : '点击剔除此包 (-' + pkg + ')'"
          @click="toggleExcludeDefault(pkg)"
        >
          <UIcon :name="excludedPackages.includes(pkg) ? 'i-lucide-minus-circle' : 'i-lucide-check'" class="size-3" />
          <span>{{ pkg }}</span>
        </button>
      </div>
    </div>
  </div>
</template>
