<script setup lang="ts">
import { registrySectionIcon } from '~/utils/registry'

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

const navItems = computed(() => [
  ...sections.value.map(section => ({ id: section.id, label: section.title, icon: registrySectionIcon(section.id) })),
  { id: 'startup', label: '启动期配置', icon: 'i-lucide-power' },
  { id: 'api-tokens', label: 'API Token', icon: 'i-lucide-key-round' },
  { id: 'runtime', label: '运行时概览', icon: 'i-lucide-activity' }
])

const invalidCount = computed(() => Object.keys(state.value?.invalid ?? {}).length)

async function refreshAll() {
  await Promise.all([load(), fetchSettings()])
}

async function handleSave() {
  const ok = await save()
  if (ok) return
  await nextTick()
  const first = dirtyKeys.value[0]
  if (first) {
    document.querySelector(`[data-field-key="${CSS.escape(first)}"]`)?.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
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
})
</script>

<template>
  <div class="max-w-6xl space-y-6" :class="dirtyCount ? 'pb-24' : ''">
    <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">系统设置</h1>
        <p class="mt-1 text-sm text-muted">动态配置、启动期只读项、API Token 与运行环境。</p>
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

    <div class="lg:grid lg:grid-cols-[13rem_minmax(0,1fr)] lg:gap-8">
      <SettingsRegistryNav :items="navItems" />

      <div class="min-w-0 space-y-6">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
          <UBadge color="success" variant="subtle" size="sm" class="rounded-md">
            动态配置
          </UBadge>
          <p class="text-xs text-muted">保存到数据库，按字段徽章标注的阶段生效。</p>
          <span v-if="state" class="font-mono text-[11px] text-dimmed">rev {{ state.revision }}</span>
          <UBadge v-if="invalidCount" color="error" variant="subtle" size="sm" class="rounded-md">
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
          <SettingsRegistrySectionCard
            v-for="section in sections"
            :key="section.id"
            :section="section"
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
        </template>

        <SettingsStartupInfoCard
          :startup="startup"
          :error="startupError"
          :loading="registryLoading"
          @retry="fetchStartup"
        />

        <SettingsApiTokensPanel />

        <p v-if="runtimeError" class="text-xs text-error">{{ runtimeError }}</p>
        <SettingsRuntimeOverview
          :settings="settings"
          :current-user="currentUser"
          :probing="probing"
          @probe="probeEngine"
          @logout="handleLogout"
        />
      </div>
    </div>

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
