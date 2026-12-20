<script setup lang="ts">
import { registrySectionIcon } from '~/utils/registry'
import { nextStickyHidden } from '~/utils/scroll'

const api = useAdminApi()
const currentUser = ref('admin')

const {
  schema,
  state,
  startup,
  startupError,
  draft,
  secretEdits,
  loading: registryLoading,
  saving,
  error: registryError,
  saveError,
  savedMessage,
  conflict,
  dirtyKeys,
  dirtySet,
  dirtyCount,
  load,
  fetchStartup,
  setValue,
  resetField,
  setSecret,
  clearSecret,
  undoSecret,
  discard,
  save
} = useRegistrySettings()

const {
  settings,
  loading: runtimeLoading,
  error: runtimeError,
  probing,
  fetchSettings,
  probeEngine
} = useSettings()

const sections = computed(() => schema.value?.sections ?? [])

// 单分区视图：下拉是唯一入口，选中项在数据刷新后尽量保持不变。
const sectionItems = computed(() => [
  ...sections.value.map(section => ({ id: section.id, label: section.title, icon: registrySectionIcon(section.id) })),
  { id: 'startup', label: '启动期配置', icon: 'i-lucide-power' },
  { id: 'mods', label: '构建修改 (Mods)', icon: 'i-lucide-puzzle' },
  { id: 'api-tokens', label: 'API Token', icon: 'i-lucide-key-round' },
  { id: 'runtime', label: '运行时概览', icon: 'i-lucide-activity' }
])

const activeId = ref('')
const activeItem = computed(() => sectionItems.value.find(item => item.id === activeId.value) ?? null)
const activeSection = computed(() => sections.value.find(section => section.id === activeId.value) ?? null)

watch(sectionItems, (items) => {
  if (!items.some(item => item.id === activeId.value)) activeId.value = items[0]?.id ?? ''
}, { immediate: true })

// 每个分区未保存的字段数，显示在下拉项里；草稿在 composable 中全局保存，切换分区不会丢失。
const dirtyBySection = computed(() => {
  const counts: Record<string, number> = {}
  for (const section of sections.value) {
    counts[section.id] = section.fields.filter(field => dirtySet.value.has(field.key)).length
  }
  return counts
})

const selectItems = computed(() => sectionItems.value.map(item => ({
  value: item.id,
  label: dirtyBySection.value[item.id] ? `${item.label} · ${dirtyBySection.value[item.id]} 项未保存` : item.label,
  icon: item.icon
})))

const invalidCount = computed(() => Object.keys(state.value?.invalid ?? {}).length)

// 顶部选择器随滚动收起：向下滚动隐藏，向上滚动或接近顶部时重新出现。
const pageRoot = ref<HTMLElement | null>(null)
const stickyHidden = ref(false)
let lastScrollY = 0

function handleScroll(event: Event) {
  const target = event.target
  // 只响应页面滚动容器，忽略下拉菜单、弹窗内部的滚动。
  const isPageScroll = target === document
    || (target instanceof Element && pageRoot.value !== null && target.contains(pageRoot.value))
  if (!isPageScroll) return
  const y = target instanceof Element ? target.scrollTop : window.scrollY
  stickyHidden.value = nextStickyHidden(stickyHidden.value, lastScrollY, y)
  lastScrollY = y
}

async function refreshAll() {
  await Promise.all([load(), fetchSettings()])
}

async function handleSave() {
  const ok = await save()
  if (ok) return
  await nextTick()
  const first = dirtyKeys.value[0]
  if (!first) return
  // 出错的字段可能不在当前分区：先切到它所在的分区，再滚动到字段。
  const owner = sections.value.find(section => section.fields.some(field => field.key === first))
  if (owner) activeId.value = owner.id
  await nextTick()
  document.querySelector(`[data-field-key="${CSS.escape(first)}"]`)?.scrollIntoView({ block: 'center', behavior: 'smooth' })
}

async function loadMe() {
  try {
    const res = await api<{ name: string }>('/me')
    if (res?.name) currentUser.value = res.name
  } catch {
    /* 忽略 */
  }
}

async function handleLogout() {
  try {
    await api('/logout', { method: 'POST' })
  } finally {
    await navigateTo('/login', { replace: true })
  }
}

onMounted(() => {
  void refreshAll()
  void loadMe()
  document.addEventListener('scroll', handleScroll, { capture: true, passive: true })
})

onBeforeUnmount(() => {
  document.removeEventListener('scroll', handleScroll, true)
})
</script>

<template>
  <div ref="pageRoot" class="max-w-6xl space-y-6" :class="dirtyCount ? 'pb-24' : ''">
    <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">系统设置</h1>
        <p class="mt-1 text-sm text-muted">动态配置、构建修改、启动期只读项、API Token 与运行环境。</p>
      </div>
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-refresh-cw"
        :loading="registryLoading || runtimeLoading"
        class="min-h-11 self-start sm:min-h-10 sm:self-auto"
        @click="refreshAll"
      >
        刷新
      </UButton>
    </header>

    <ErrorState
      v-if="registryError && !schema"
      title="配置注册表读取失败"
      :description="registryError"
      @retry="load"
    />

    <!-- 唯一入口：分区下拉；滚动时向上收起 -->
    <div
      class="sticky top-0 z-20 bg-default py-2 transition-transform duration-200 ease-out"
      :class="stickyHidden ? '-translate-y-full' : 'translate-y-0'"
      :inert="stickyHidden || undefined"
    >
      <label for="settings-section" class="sr-only">选择设置分区</label>
      <USelect
        id="settings-section"
        :model-value="activeId"
        :items="selectItems"
        :icon="activeItem?.icon"
        size="lg"
        class="h-11 w-full"
        @update:model-value="value => activeId = String(value)"
      />
    </div>

    <div v-if="activeSection || savedMessage" class="flex flex-wrap items-center gap-x-3 gap-y-2">
      <UBadge v-if="activeSection" color="success" variant="soft" size="sm" class="rounded-md">
        动态配置
      </UBadge>
      <p v-if="activeSection" class="text-xs text-muted">保存到数据库，按字段徽章标注的阶段生效。</p>
      <span v-if="activeSection && state" class="font-mono text-[11px] text-dimmed">rev {{ state.revision }}</span>
      <UBadge v-if="activeSection && invalidCount" color="error" variant="soft" size="sm" class="rounded-md">
        {{ invalidCount }} 项存储值无效
      </UBadge>
      <p v-if="savedMessage" class="inline-flex items-center gap-1 text-xs font-medium text-success">
        <UIcon name="i-lucide-check" class="size-3.5" />
        {{ savedMessage }}
      </p>
    </div>

    <div
      v-if="registryError && schema"
      class="rounded-lg border border-error/30 bg-error/10 px-3 py-2 text-xs text-error"
      role="alert"
    >
      {{ registryError }}
    </div>

    <div
      v-if="saveError"
      class="flex items-start gap-2 rounded-lg border px-3 py-2 text-xs"
      :class="conflict ? 'border-warning/30 bg-warning/10 text-warning' : 'border-error/30 bg-error/10 text-error'"
      role="alert"
    >
      <UIcon :name="conflict ? 'i-lucide-refresh-cw' : 'i-lucide-circle-alert'" class="mt-0.5 size-3.5 shrink-0" />
      <span>{{ saveError }}</span>
    </div>

    <div v-if="registryLoading && !schema" class="flex items-center gap-2 py-4 text-sm text-muted">
      <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" />
      正在加载配置注册表…
    </div>

    <template v-else>
      <Transition name="section-swap" mode="out-in">
        <div :key="activeId" class="space-y-6">
          <SettingsRegistrySectionCard
            v-if="activeSection"
            :section="activeSection"
            :values="state?.values ?? {}"
            :draft="draft"
            :effective="state?.effective ?? {}"
            :defaults="state?.defaults ?? {}"
            :secrets-set="state?.secrets_set ?? {}"
            :secret-edits="secretEdits"
            :dirty-set="dirtySet"
            :invalid="state?.invalid ?? {}"
            @update="setValue"
            @reset="resetField"
            @secret="setSecret"
            @clear-secret="clearSecret"
            @undo-secret="undoSecret"
          />

          <SettingsStartupInfoCard
            v-else-if="activeId === 'startup'"
            :startup="startup"
            :error="startupError"
            :loading="registryLoading"
            @retry="fetchStartup"
          />

          <SettingsModsPanel v-else-if="activeId === 'mods'" />

          <SettingsApiTokensPanel v-else-if="activeId === 'api-tokens'" />

          <template v-else-if="activeId === 'runtime'">
            <p v-if="runtimeError" class="text-xs text-error">{{ runtimeError }}</p>
            <SettingsRuntimeOverview
              :settings="settings"
              :current-user="currentUser"
              :probing="probing"
              @probe="probeEngine"
              @logout="handleLogout"
            />
          </template>
        </div>
      </Transition>
    </template>

    <SettingsSaveBar
      v-if="dirtyCount"
      :count="dirtyCount"
      :saving="saving"
      hint="保存后按字段标注的阶段生效"
      discard-label="丢弃改动"
      @save="handleSave"
      @discard="discard"
    />
  </div>
</template>

<style>
.section-swap-enter-active,
.section-swap-leave-active {
  transition: opacity 140ms ease, transform 140ms ease;
}

.section-swap-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.section-swap-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .section-swap-enter-active,
  .section-swap-leave-active {
    transition: none;
  }
}
</style>
