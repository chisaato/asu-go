<script setup lang="ts">
import { useSettings } from '~/composables/useSettings'

const api = useAdminApi()
const currentUser = ref('admin')
const timeoutInput = ref('')
const timeoutMessage = ref('')
const configMessage = ref('')
const expertOpen = ref(false)
const dangerOpen = ref(false)

const {
  settings,
  jobTimeout,
  configOverlay,
  configConfigured,
  loading,
  savingConfig,
  savingJobTimeout,
  probing,
  error,
  overlay,
  overlayDraft,
  overlayLoading,
  savingOverlay,
  deletingOverlay,
  overlayError,
  overlayUnavailable,
  overlayFieldErrors,
  overlayGeneralError,
  overlaySavedMessage,
  dirtyPaths,
  fetchSettings,
  fetchJobTimeout,
  fetchOverlay,
  saveOverlay,
  deleteOverlay,
  setDraftValue,
  resetDraftValue,
  discardDraft,
  fetchConfigOverlay,
  saveConfigOverlay,
  saveJobTimeout,
  probeEngine
} = useSettings()

const dirtyCount = computed(() => dirtyPaths.value.length)
const sections = computed(() => overlay.value?.schema.sections ?? [])

const navItems = computed(() => [
  ...sections.value.map(section => ({ id: section.id, label: section.label, icon: section.icon })),
  { id: 'job-timeout', label: '构建超时', icon: 'i-lucide-timer' },
  { id: 'runtime-engine', label: '运行引擎', icon: 'i-lucide-container' },
  { id: 'environment', label: '运行环境', icon: 'i-lucide-sliders-horizontal' }
])

const environmentRows = computed(() => {
  if (!settings.value) return []
  return [
    { label: 'HTTP 监听地址', value: settings.value.server.listen },
    { label: '数据目录', value: settings.value.storage.data_dir },
    { label: '日志输出', value: `${settings.value.server.log_level} · ${settings.value.server.log_format}` },
    { label: '默认发行版', value: settings.value.build.default_distro },
    { label: '并发构建槽位', value: `${settings.value.runner.concurrency} 个` },
    { label: '元数据驱动', value: settings.value.storage.driver },
    { label: 'CORS 来源', value: settings.value.server.cors_origins.join(', ') || '同源' }
  ]
})

watch(jobTimeout, value => {
  if (value) timeoutInput.value = value.job_timeout
}, { immediate: true })

async function refreshAll() {
  await Promise.all([fetchSettings(), fetchJobTimeout(), fetchOverlay()])
}

async function handleSaveJobTimeout() {
  timeoutMessage.value = ''
  try {
    await saveJobTimeout(timeoutInput.value.trim())
    timeoutMessage.value = '已保存，下一次构建起生效（无需重启）'
  } catch (e) {
    timeoutMessage.value = getApiErrorMessage(e, '保存失败')
  }
}

async function handleSaveOverlay() {
  const ok = await saveOverlay()
  if (ok) return
  await nextTick()
  const firstError = Object.keys(overlayFieldErrors.value)[0]
  if (firstError) {
    document.querySelector(`[data-field-path="${CSS.escape(firstError)}"]`)?.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
}

async function handleDeleteOverlay() {
  const ok = await deleteOverlay()
  if (ok) dangerOpen.value = false
}

async function handleSaveConfig() {
  configMessage.value = ''
  try {
    await saveConfigOverlay(configOverlay.value)
    configMessage.value = '已保存，重启服务后生效'
  } catch (e) {
    configMessage.value = getApiErrorMessage(e, '保存失败')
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
  void fetchConfigOverlay()
  void loadMe()
})
</script>

<template>
  <div class="max-w-6xl space-y-6" :class="dirtyCount ? 'pb-24' : ''">
    <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">系统设置</h1>
        <p class="mt-1 text-sm text-muted">配置覆盖、构建超时与运行环境。保存的覆盖项在服务重启后生效。</p>
      </div>
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-refresh-cw"
        :loading="loading"
        class="min-h-10 self-start sm:self-auto"
        @click="refreshAll"
      >
        刷新
      </UButton>
    </header>

    <ErrorState
      v-if="error"
      title="配置读取失败"
      :description="error"
      @retry="fetchSettings"
    />

    <div class="lg:grid lg:grid-cols-[13rem_minmax(0,1fr)] lg:items-start lg:gap-8">
      <SettingsSectionNav :items="navItems" />

      <div class="min-w-0 space-y-6">
        <!-- 配置覆盖状态 -->
        <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
          <UBadge :color="overlay?.configured ? 'success' : 'neutral'" variant="subtle" size="sm" class="rounded-md">
            {{ overlay?.configured ? '数据库覆盖已启用' : '未设置数据库覆盖' }}
          </UBadge>
          <p class="text-xs text-muted">覆盖值叠加在配置文件之上，带「数据库覆盖」徽章的字段来自这里。</p>
          <p v-if="overlaySavedMessage" class="inline-flex items-center gap-1 text-xs font-medium text-success">
            <UIcon name="i-lucide-check" class="size-3.5" />
            {{ overlaySavedMessage }}
          </p>
        </div>

        <p v-if="overlayGeneralError" class="text-xs text-error">{{ overlayGeneralError }}</p>

        <div v-if="overlayLoading && !overlay" class="flex items-center gap-2 py-4 text-sm text-muted">
          <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" />
          正在加载配置结构…
        </div>

        <ErrorState
          v-else-if="overlayError"
          title="结构化配置加载失败"
          :description="overlayError"
          @retry="fetchOverlay"
        />

        <div v-else-if="overlayUnavailable" class="rounded-xl border border-default bg-elevated/50 p-4 sm:p-5">
          <p class="text-sm font-medium text-default">结构化配置接口暂不可用</p>
          <p class="mt-1 text-xs text-muted">当前后端未返回配置结构。你仍可使用页面底部的「专家模式」编辑 YAML 覆盖，或稍后刷新重试。</p>
        </div>

        <SettingsSectionCard
          v-for="section in sections"
          :key="section.id"
          :section="section"
          :values="overlay?.values ?? {}"
          :draft="overlayDraft"
          :effective="overlay?.effective ?? {}"
          :secrets-set="overlay?.secrets_set ?? []"
          :dirty-paths="dirtyPaths"
          :errors="overlayFieldErrors"
          @update="setDraftValue"
          @reset="resetDraftValue"
        />

        <!-- 构建超时 -->
        <section id="job-timeout" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
          <header class="flex flex-wrap items-center justify-between gap-3 border-b border-default p-4 sm:p-5">
            <div class="flex items-center gap-3">
              <div class="rounded-md bg-muted p-2 text-muted">
                <UIcon name="i-lucide-timer" class="size-4" />
              </div>
              <div>
                <h2 class="text-sm font-semibold text-highlighted">构建超时</h2>
                <p class="mt-1 text-xs text-muted">单次构建最长执行时间，超时会被终止并标记为 timeout。</p>
              </div>
            </div>
            <UBadge :color="jobTimeout?.configured ? 'success' : 'neutral'" variant="subtle" size="sm" class="rounded-md">
              {{ jobTimeout?.configured ? '数据库设置' : '配置文件默认' }}
            </UBadge>
          </header>
          <div class="space-y-3 p-4 sm:p-5">
            <div class="flex flex-col gap-3 sm:flex-row sm:items-end">
              <label class="min-w-0 flex-1">
                <span class="mb-2 block text-sm font-medium text-default">超时时长（Go duration）</span>
                <UInput v-model="timeoutInput" placeholder="例如 15m 或 1h30m" class="h-10 w-full font-mono" />
              </label>
              <UButton
                color="neutral"
                variant="outline"
                icon="i-lucide-save"
                :loading="savingJobTimeout"
                class="min-h-10"
                @click="handleSaveJobTimeout"
              >
                保存
              </UButton>
            </div>
            <p class="text-xs text-muted">
              当前生效：<span class="font-mono text-default">{{ jobTimeout?.job_timeout || '未知' }}</span>。下一次发起构建时读取，无需重启。
            </p>
            <p v-if="timeoutMessage" class="text-xs" :class="timeoutMessage.startsWith('已保存') ? 'text-success' : 'text-error'">
              {{ timeoutMessage }}
            </p>
          </div>
        </section>

        <!-- 容器执行引擎 -->
        <section v-if="settings" id="runtime-engine" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
          <header class="flex flex-wrap items-center justify-between gap-3 border-b border-default p-4 sm:p-5">
            <div class="flex items-center gap-3">
              <div class="rounded-md bg-muted p-2 text-muted">
                <UIcon name="i-lucide-container" class="size-4" />
              </div>
              <div>
                <h2 class="text-sm font-semibold text-highlighted">容器执行引擎</h2>
                <p class="mt-1 flex items-center gap-2 text-xs text-muted">
                  <span class="size-1.5 rounded-full bg-success" />
                  引擎连接就绪
                </p>
              </div>
            </div>
            <UButton
              color="neutral"
              variant="outline"
              size="sm"
              icon="i-lucide-activity"
              :loading="probing"
              @click="probeEngine"
            >
              重新探测
            </UButton>
          </header>
          <div class="p-4 sm:p-5">
            <dl class="grid grid-cols-2 gap-4 sm:grid-cols-4">
              <div>
                <dt class="text-xs text-muted">运行时类型</dt>
                <dd class="mt-1 font-mono text-sm font-medium capitalize text-highlighted">{{ settings.engine?.type || settings.runner.engine_type }}</dd>
              </div>
              <div>
                <dt class="text-xs text-muted">引擎版本</dt>
                <dd class="mt-1 font-mono text-sm font-medium text-highlighted">{{ settings.engine?.version || '未知' }}</dd>
              </div>
              <div>
                <dt class="text-xs text-muted">Socket 延迟</dt>
                <dd class="mt-1 font-mono text-sm font-medium text-highlighted">{{ settings.engine?.latency_ms ?? '—' }} ms</dd>
              </div>
              <div>
                <dt class="text-xs text-muted">活跃构建容器</dt>
                <dd class="mt-1 font-mono text-sm font-medium text-highlighted">{{ settings.engine?.containers ?? 0 }} 个</dd>
              </div>
            </dl>
            <dl class="mt-4 space-y-2 border-t border-default pt-4 text-xs">
              <div class="flex flex-col gap-1 sm:flex-row sm:gap-2">
                <dt class="shrink-0 text-muted">Socket 路径</dt>
                <dd class="break-all font-mono text-default">{{ settings.engine?.socket || settings.runner.engine_socket }}</dd>
              </div>
              <div class="flex flex-col gap-1 sm:flex-row sm:gap-2">
                <dt class="shrink-0 text-muted">容器网络</dt>
                <dd class="break-all font-mono text-default">{{ settings.runner.network }}</dd>
              </div>
            </dl>
          </div>
        </section>

        <!-- 运行环境摘要 -->
        <section v-if="settings" id="environment" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
          <header class="flex items-center gap-3 border-b border-default p-4 sm:p-5">
            <div class="rounded-md bg-muted p-2 text-muted">
              <UIcon name="i-lucide-sliders-horizontal" class="size-4" />
            </div>
            <div>
              <h2 class="text-sm font-semibold text-highlighted">运行环境</h2>
              <p class="mt-1 text-xs text-muted">当前进程实际使用的关键配置，只读。</p>
            </div>
          </header>
          <dl class="divide-y divide-default">
            <div v-for="row in environmentRows" :key="row.label" class="flex items-center justify-between gap-4 px-4 py-3 sm:px-5">
              <dt class="shrink-0 text-xs text-muted">{{ row.label }}</dt>
              <dd class="min-w-0 truncate text-right font-mono text-xs text-default" :title="row.value">{{ row.value }}</dd>
            </div>
          </dl>
        </section>

        <!-- 会话与版本 -->
        <div v-if="settings" class="grid gap-4 sm:grid-cols-2">
          <section class="rounded-xl border border-default bg-elevated/50 p-4 sm:p-5">
            <div class="flex items-center justify-between gap-3">
              <h2 class="text-sm font-semibold text-highlighted">当前管理会话</h2>
              <span class="inline-flex items-center gap-2 text-xs text-muted">
                <span class="size-1.5 rounded-full bg-success" />
                在线
              </span>
            </div>
            <div class="mt-4 flex items-center gap-2">
              <p class="text-lg font-semibold tracking-tight text-highlighted">{{ currentUser }}</p>
              <UBadge color="neutral" variant="subtle" size="sm" class="rounded-md">管理员</UBadge>
            </div>
            <p class="mt-1 text-xs text-muted">凭证方式：HttpOnly 安全 Cookie 会话</p>
            <UButton
              color="error"
              variant="soft"
              size="sm"
              icon="i-lucide-log-out"
              class="mt-4"
              @click="handleLogout"
            >
              退出当前会话
            </UButton>
          </section>

          <section class="rounded-xl border border-default bg-elevated/50 p-4 sm:p-5">
            <h2 class="text-sm font-semibold text-highlighted">实例版本</h2>
            <p class="mt-4 font-mono text-lg font-semibold tracking-tight text-highlighted">{{ settings.version.version }}</p>
            <dl class="mt-2 space-y-1 text-xs">
              <div class="flex gap-2">
                <dt class="text-muted">构建时间</dt>
                <dd class="font-mono text-default">{{ settings.version.build_time }}</dd>
              </div>
              <div class="flex gap-2">
                <dt class="text-muted">Go 运行时</dt>
                <dd class="font-mono text-default">{{ settings.version.go_version }}</dd>
              </div>
            </dl>
          </section>
        </div>

        <!-- 专家模式 -->
        <section class="rounded-xl border border-default bg-elevated/50">
          <button
            type="button"
            class="flex w-full items-center justify-between gap-3 p-4 text-left sm:p-5"
            :aria-expanded="expertOpen"
            @click="expertOpen = !expertOpen"
          >
            <span class="flex min-w-0 items-center gap-3">
              <span class="rounded-md bg-muted p-2 text-muted">
                <UIcon name="i-lucide-file-code-2" class="size-4" />
              </span>
              <span class="min-w-0">
                <span class="flex flex-wrap items-center gap-2">
                  <span class="text-sm font-semibold text-highlighted">专家模式（YAML 覆盖）</span>
                  <UBadge :color="configConfigured ? 'success' : 'neutral'" variant="subtle" size="sm" class="rounded-md">
                    {{ configConfigured ? '已有覆盖' : '未设置' }}
                  </UBadge>
                </span>
                <span class="mt-1 block text-xs text-muted">直接编辑原始 YAML 片段，用于结构化表单未覆盖的场景。</span>
              </span>
            </span>
            <UIcon :name="expertOpen ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'" class="size-4 shrink-0 text-muted" />
          </button>

          <div v-if="expertOpen" class="space-y-3 border-t border-default p-4 sm:p-5">
            <UTextarea
              v-model="configOverlay"
              :rows="10"
              placeholder="queue:&#10;  max_concurrent_builds: 4&#10;cleaner:&#10;  interval: 30m"
              class="w-full font-mono text-xs"
            />
            <div class="flex flex-wrap items-center gap-3">
              <UButton
                color="neutral"
                variant="outline"
                icon="i-lucide-save"
                :loading="savingConfig"
                @click="handleSaveConfig"
              >
                保存 YAML 覆盖
              </UButton>
              <span class="text-xs text-muted">仅填写要覆盖的字段，保存前后端会校验配置是否合法。</span>
            </div>
            <p v-if="configMessage" class="text-xs" :class="configMessage.startsWith('已保存') ? 'text-success' : 'text-error'">
              {{ configMessage }}
            </p>
          </div>
        </section>

        <!-- 危险操作 -->
        <SettingsOverlayDangerZone
          v-model:open="dangerOpen"
          :configured="overlay?.configured ?? false"
          :loading="deletingOverlay"
          @confirm="handleDeleteOverlay"
        />

        <SettingsSaveBar
          v-if="dirtyCount"
          :count="dirtyCount"
          :saving="savingOverlay"
          @save="handleSaveOverlay"
          @discard="discardDraft"
        />
      </div>
    </div>
  </div>
</template>
