<script setup lang="ts">
import { type Job, type ReplayParams, prettyJSON, toReplayOptions } from '~/utils/jobs'
import { parseClient, formatBytes } from '~/utils/format'

const route = useRoute()
const api = useAdminApi()
const jobId = computed(() => route.params.id as string)

// 任务基础数据
const job = ref<Job | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)

// 实时日志状态
const rawLogs = ref('')
const logsLoading = ref(false)

// 标签页定义
const tabItems = [
  { label: '执行日志', value: 'logs', icon: 'i-lucide-terminal' },
  { label: '原始请求', value: 'request', icon: 'i-lucide-file-json' },
  { label: '软件包', value: 'packages', icon: 'i-lucide-package' },
  { label: '产物文件', value: 'artifacts', icon: 'i-lucide-download' },
  { label: '元数据', value: 'meta', icon: 'i-lucide-info' }
]
const activeTab = ref('logs')

// 操作确认框状态
const cancelDialogOpen = ref(false)
const cancelBusy = ref(false)
const replayDialogOpen = ref(false)
const replayBusy = ref(false)

async function fetchJobDetail() {
  loading.value = true
  error.value = null
  try {
    job.value = await api<Job>(`/jobs/${encodeURIComponent(jobId.value)}`)
  } catch (e) {
    error.value = getApiErrorMessage(e, '无法获取任务详情')
  } finally {
    loading.value = false
  }
}

// 日志拉取与流式处理
let eventSource: EventSource | null = null
function connectLogStream() {
  if (typeof window === 'undefined') return
  const isRunning = job.value?.status === 'running' || job.value?.status === 'queued'

  if (isRunning) {
    // 运行中任务连接实时流
    try {
      eventSource = new EventSource(`/admin/api/jobs/${encodeURIComponent(jobId.value)}/stream`)
      eventSource.addEventListener('log', (e: MessageEvent) => {
        rawLogs.value += e.data + '\n'
      })
      eventSource.addEventListener('stage', (e: MessageEvent) => {
        try {
          const payload = JSON.parse(e.data)
          if (job.value && payload.name) {
            job.value.stage = payload.name
            if (!job.value.stages) job.value.stages = []
            job.value.stages.push({ name: payload.name, at: payload.at || new Date().toISOString() })
          }
        } catch {
          /* 忽略 */
        }
      })
      eventSource.addEventListener('status', (e: MessageEvent) => {
        if (job.value) job.value.status = e.data
      })
      eventSource.addEventListener('end', () => {
        if (eventSource) {
          eventSource.close()
          eventSource = null
        }
        void fetchJobDetail()
      })
      eventSource.onerror = () => {
        // SSE 失败降级为单次普通 log 请求
        if (eventSource) {
          eventSource.close()
          eventSource = null
        }
        void fetchStaticLog()
      }
    } catch {
      void fetchStaticLog()
    }
  } else {
    // 已结束任务单次读取完整日志
    void fetchStaticLog()
  }
}

async function fetchStaticLog() {
  logsLoading.value = true
  try {
    const text = await $fetch<string>(`/admin/api/jobs/${encodeURIComponent(jobId.value)}/log`, {
      credentials: 'same-origin',
      headers: { 'X-Requested-With': 'asu-admin' },
      responseType: 'text'
    })
    rawLogs.value = text
  } catch {
    rawLogs.value = '暂无已归档的日志输出'
  } finally {
    logsLoading.value = false
  }
}

// 取消任务
async function executeCancel() {
  cancelBusy.value = true
  try {
    await api(`/jobs/${encodeURIComponent(jobId.value)}/cancel`, { method: 'POST' })
    cancelDialogOpen.value = false
    await fetchJobDetail()
  } finally {
    cancelBusy.value = false
  }
}

// 诊断重放
function openReplayDialog() {
  replayDialogOpen.value = true
}

async function executeReplay(params: ReplayParams) {
  replayBusy.value = true
  try {
    const res = await api<{ id?: string, request_hash?: string }>(`/jobs/${encodeURIComponent(jobId.value)}/replay`, {
      method: 'POST',
      body: {
        options: toReplayOptions(params)
      }
    })
    replayDialogOpen.value = false
    const newId = res.id || res.request_hash
    if (newId) {
      await navigateTo(`/jobs/${newId}`)
    }
  } finally {
    replayBusy.value = false
  }
}

// 提取产物列表信息
const artifactsList = computed(() => {
  if (!job.value?.result || typeof job.value.result !== 'object') return []
  const res = job.value.result as { files?: { name: string, size?: number, sha256?: string }[], images?: { name: string, size?: number, sha256?: string }[] }
  return res.files || res.images || []
})

// 提取包列表
const buildCmdPackages = computed<string[]>(() => {
  if (!job.value?.request || typeof job.value.request !== 'object') return []
  const req = job.value.request as { packages?: string[] }
  return req.packages || []
})

onMounted(async () => {
  await fetchJobDetail()
  connectLogStream()
})

onUnmounted(() => {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
})
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <!-- 面包屑与快速返回 -->
    <div class="flex min-w-0 items-center gap-2 text-xs text-muted">
      <NuxtLink to="/jobs" class="flex min-h-9 shrink-0 items-center gap-1 whitespace-nowrap hover:text-default">
        <UIcon name="i-lucide-arrow-left" class="size-3.5" />
        <span>返回任务列表</span>
      </NuxtLink>
      <span class="shrink-0 text-dimmed">/</span>
      <span class="min-w-0 truncate font-mono text-default">{{ jobId }}</span>
    </div>

    <!-- 加载与错误态 -->
    <div v-if="loading" class="py-12 text-center text-muted">
      <UIcon name="i-lucide-loader-2" class="mx-auto mb-2 size-6 animate-spin text-primary" />
      <p class="text-sm">正在载入任务详情与构建上下文…</p>
    </div>

    <ErrorState
      v-else-if="error"
      title="任务不存在或已清理"
      :description="error"
      @retry="fetchJobDetail"
    />

    <template v-else-if="job">
      <!-- 头部：信息概览与操作栏 -->
      <div class="flex flex-col gap-4 rounded-xl border border-default bg-elevated p-4 sm:p-5 lg:flex-row lg:items-center lg:justify-between">
        <div class="min-w-0 space-y-2">
          <div class="flex flex-wrap items-center gap-2">
            <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">{{ job.profile }}</h1>
            <StatusBadge :status="job.status" size="md" />
            <UBadge color="neutral" variant="subtle" size="sm" class="font-mono">
              {{ job.distro || 'openwrt' }} · {{ job.version }} · {{ job.target }}
            </UBadge>
          </div>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-muted">
            <span class="flex items-center gap-1">
              <UIcon name="i-lucide-laptop" class="size-3.5" />
              <span>客户端: {{ parseClient(job.client) }}</span>
            </span>
            <span class="flex items-center gap-1">
              <UIcon name="i-lucide-clock" class="size-3.5" />
              <span>耗时: </span>
              <DurationText :started-at="job.started_at" :finished-at="job.finished_at" :duration-ms="job.duration_ms" />
            </span>
            <span v-if="job.replay_of" class="flex items-center gap-1">
              <UIcon name="i-lucide-history" class="size-3.5" />
              <span>重放自: </span>
              <NuxtLink :to="`/jobs/${job.replay_of}`" class="font-mono text-default underline underline-offset-2 hover:text-highlighted">{{ job.replay_of.slice(0, 8) }}</NuxtLink>
            </span>
            <span v-if="job.purge_at" class="flex items-center gap-1 text-warning">
              <UIcon name="i-lucide-timer-off" class="size-3.5" />
              <span>环境销毁倒计时</span>
            </span>
          </div>
        </div>

        <!-- 操作按钮组 -->
        <div class="flex flex-wrap items-center gap-2 lg:shrink-0">
          <UButton
            v-if="['queued', 'running'].includes(job.status)"
            color="error"
            variant="soft"
            icon="i-lucide-square"
            class="min-h-10"
            @click="cancelDialogOpen = true"
          >
            终止构建
          </UButton>
          <UButton
            v-if="['failed', 'done', 'timeout'].includes(job.status)"
            color="neutral"
            variant="outline"
            icon="i-lucide-refresh-cw"
            class="min-h-10"
            @click="openReplayDialog"
          >
            诊断重放
          </UButton>
        </div>
      </div>

      <!-- 阶段时间线 -->
      <section class="rounded-xl border border-default bg-elevated p-4 sm:p-5">
        <h2 class="mb-4 flex items-center gap-2 text-sm font-semibold text-highlighted">
          <UIcon name="i-lucide-milestone" class="size-4 text-muted" />
          <span>构建阶段演进</span>
        </h2>
        <StageTimeline
          :current-stage="job.stage"
          :status="job.status"
          :stages="job.stages"
          :started-at="job.started_at"
          :finished-at="job.finished_at"
        />
      </section>

      <!-- 标签页导航与内容 -->
      <div class="space-y-4">
        <!-- 标签切换栏：手机横向滚动 -->
        <div class="flex items-center overflow-x-auto border-b border-default" role="tablist">
          <button
            v-for="tab in tabItems"
            :key="tab.value"
            type="button"
            role="tab"
            :aria-selected="activeTab === tab.value"
            class="-mb-px flex min-h-11 shrink-0 items-center gap-1.5 border-b-2 px-3 text-sm font-medium transition-colors cursor-pointer"
            :class="[
              activeTab === tab.value
                ? 'border-primary text-highlighted'
                : 'border-transparent text-muted hover:text-default'
            ]"
            @click="activeTab = tab.value"
          >
            <UIcon :name="tab.icon" class="size-4" />
            <span>{{ tab.label }}</span>
          </button>
        </div>

        <!-- 标签页内容：1. 实时终端 -->
        <div v-show="activeTab === 'logs'" class="h-[70dvh] md:h-[600px]">
          <LogTerminal
            :raw-logs="rawLogs"
            :running="job.status === 'running'"
            :job-id="job.id"
          />
        </div>

        <!-- 标签页内容：2. 原始请求 -->
        <section v-show="activeTab === 'request'" class="rounded-xl border border-default bg-elevated">
          <header class="border-b border-default px-4 py-3 sm:px-5">
            <h3 class="text-sm font-semibold text-highlighted">原始构建参数 JSON</h3>
          </header>
          <div class="p-4 sm:p-5">
            <pre class="max-h-96 overflow-x-auto rounded-md bg-muted p-4 font-mono text-xs leading-relaxed">{{ prettyJSON(job.request) }}</pre>
          </div>
        </section>

        <!-- 标签页内容：3. 软件包清单 -->
        <section v-show="activeTab === 'packages'" class="rounded-xl border border-default bg-elevated">
          <header class="border-b border-default px-4 py-3 sm:px-5">
            <h3 class="text-sm font-semibold text-highlighted">软件包清单</h3>
            <p class="mt-1 text-xs text-muted">本次构建命令请求包含的软件包</p>
          </header>
          <div class="p-4 sm:p-5">
            <div v-if="buildCmdPackages.length > 0" class="flex max-h-80 flex-wrap gap-1.5 overflow-y-auto">
              <UBadge
                v-for="pkg in buildCmdPackages"
                :key="pkg"
                :color="pkg.startsWith('-') ? 'error' : 'neutral'"
                variant="subtle"
                class="font-mono text-xs"
              >
                {{ pkg }}
              </UBadge>
            </div>
            <p v-else class="text-sm text-muted">使用默认包集合，未声明额外软件包</p>
          </div>
        </section>

        <!-- 标签页内容：4. 产物文件 -->
        <section v-show="activeTab === 'artifacts'" class="rounded-xl border border-default bg-elevated">
          <header class="border-b border-default px-4 py-3 sm:px-5">
            <h3 class="text-sm font-semibold text-highlighted">产物文件</h3>
            <p class="mt-1 text-xs text-muted">生成的固件镜像与校验文件</p>
          </header>
          <div v-if="artifactsList.length > 0" class="divide-y divide-default">
            <div
              v-for="(file, idx) in artifactsList"
              :key="idx"
              class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-5"
            >
              <div class="min-w-0 flex-1 space-y-1">
                <p class="truncate font-mono text-sm font-medium text-default">{{ file.name }}</p>
                <p class="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-muted">
                  <span>大小: {{ formatBytes(file.size) }}</span>
                  <span v-if="file.sha256" class="truncate">SHA256: {{ file.sha256.slice(0, 16) }}…</span>
                </p>
              </div>
              <UButton
                :to="`/store/${job.id}/${file.name}`"
                target="_blank"
                color="neutral"
                variant="outline"
                icon="i-lucide-download"
                class="min-h-10"
              >
                下载
              </UButton>
            </div>
          </div>
          <div v-else class="p-8 text-center text-sm text-muted">
            {{ job.status === 'done' ? '暂未解析到产物列表' : '构建尚未完成或失败，无产物可用' }}
          </div>
        </section>

        <!-- 标签页内容：5. 元数据 -->
        <section v-show="activeTab === 'meta'" class="rounded-xl border border-default bg-elevated">
          <header class="border-b border-default px-4 py-3 sm:px-5">
            <h3 class="text-sm font-semibold text-highlighted">元数据</h3>
          </header>
          <div class="grid grid-cols-1 gap-4 p-4 text-xs sm:p-5 md:grid-cols-2">
            <div class="space-y-1">
              <span class="text-muted">任务 Request Hash</span>
              <p class="break-all font-mono text-default">{{ job.id }}</p>
            </div>
            <div class="space-y-1">
              <span class="text-muted">容器 Handle</span>
              <p class="break-all font-mono text-default">{{ job.handle || '未保留（已销毁）' }}</p>
            </div>
            <div class="space-y-1">
              <span class="text-muted">入队时间</span>
              <p class="font-mono text-default">{{ job.enqueued_at }}</p>
            </div>
            <div class="space-y-1">
              <span class="text-muted">启动时间</span>
              <p class="font-mono text-default">{{ job.started_at || '尚未开始' }}</p>
            </div>
            <div class="space-y-1">
              <span class="text-muted">完成时间</span>
              <p class="font-mono text-default">{{ job.finished_at || '尚未结束' }}</p>
            </div>
            <div class="space-y-1">
              <span class="text-muted">异常信息</span>
              <p class="break-all font-mono" :class="job.error ? 'text-error' : 'text-default'">{{ job.error || '无异常' }}</p>
            </div>
          </div>
        </section>
      </div>
    </template>

    <!-- 取消确认弹窗 -->
    <ConfirmDialog
      v-model:open="cancelDialogOpen"
      title="终止当前构建"
      description="确定要强制终止当前任务吗？容器将被销毁。"
      :loading="cancelBusy"
      @confirm="executeCancel"
      @cancel="cancelDialogOpen = false"
    />

    <ReplayOptionsDialog
      v-model:open="replayDialogOpen"
      title="发起诊断重放 (Replay)"
      description="基于相同构建参数重新启动，可单独指定本次任务的参数"
      :busy="replayBusy"
      :job-id="jobId"
      :defaults="{ verbose: true, keep_container: true }"
      @submit="executeReplay"
    />
  </div>
</template>
