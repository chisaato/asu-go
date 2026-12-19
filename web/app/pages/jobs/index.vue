<script setup lang="ts">
import { type Job, type ReplayParams, statuses, relativeTime, absoluteTime, toReplayOptions } from '~/utils/jobs'
import { parseClient } from '~/utils/format'

const route = useRoute()
const router = useRouter()
const api = useAdminApi()
const { on: onEvent } = useEventStream()

// 查询参数同步到 URL
const page = ref(Number(route.query.page) || 1)
const statusFilter = ref((route.query.status as string) || 'all')
const distroFilter = ref((route.query.distro as string) || '')
const searchKeyword = ref((route.query.q as string) || '')
const pageSize = 25

// 选中的批量操作 ID 集合
const selectedIds = ref<Set<string>>(new Set())

// 对话框状态（重试与诊断重放共用参数对话框）
const replayDialogOpen = ref(false)
const replayingJob = ref<Job | null>(null)
const retryDialogOpen = ref(false)
const retryingJob = ref<Job | null>(null)
const replayBusy = ref(false)

const diagnosticDefaults: Partial<ReplayParams> = { verbose: true, keep_container: true }
const retryDefaults: Partial<ReplayParams> = { verbose: false, keep_container: false }

const cancelDialogOpen = ref(false)
const cancelingId = ref<string | null>(null)
const cancelBusy = ref(false)

const deleteBatchDialogOpen = ref(false)
const deleteBusy = ref(false)

// 监听并同步到 URL Query
watch([page, statusFilter, distroFilter, searchKeyword], () => {
  const query: Record<string, string | number> = {}
  if (page.value > 1) query.page = page.value
  if (statusFilter.value && statusFilter.value !== 'all') query.status = statusFilter.value
  if (distroFilter.value) query.distro = distroFilter.value
  if (searchKeyword.value) query.q = searchKeyword.value
  void router.replace({ query })
})

// 数据获取
const { data, status: loadStatus, error, refresh } = await useAsyncData('admin-jobs', async () => {
  const queryParams: Record<string, string | number> = {
    page: page.value,
    page_size: pageSize
  }
  if (statusFilter.value && statusFilter.value !== 'all') queryParams.status = statusFilter.value
  if (distroFilter.value) queryParams.distro = distroFilter.value
  if (searchKeyword.value) queryParams.q = searchKeyword.value

  return await api<{ items: Job[], total: number }>('/jobs', {
    query: queryParams
  })
}, { watch: [page, statusFilter, distroFilter] })

// 搜索按键回车即触发刷新
function onSearch() {
  page.value = 1
  void refresh()
}

// 订阅事件流自动刷新
onMounted(() => {
  onEvent('job.created', () => { void refresh() })
  onEvent('job.updated', () => { void refresh() })
  onEvent('job.finished', () => { void refresh() })
})

// 多选管理
const isAllSelected = computed(() => {
  const items = data.value?.items || []
  return items.length > 0 && items.every(j => selectedIds.value.has(j.id))
})

function toggleSelectAll() {
  const items = data.value?.items || []
  if (isAllSelected.value) {
    selectedIds.value.clear()
  } else {
    items.forEach(j => selectedIds.value.add(j.id))
  }
}

function toggleSelectRow(id: string) {
  if (selectedIds.value.has(id)) {
    selectedIds.value.delete(id)
  } else {
    selectedIds.value.add(id)
  }
}

// 行操作：取消
function openCancelDialog(id: string) {
  cancelingId.value = id
  cancelDialogOpen.value = true
}

async function executeCancel() {
  if (!cancelingId.value) return
  cancelBusy.value = true
  try {
    await api(`/jobs/${encodeURIComponent(cancelingId.value)}/cancel`, { method: 'POST' })
    cancelDialogOpen.value = false
    cancelingId.value = null
    await refresh()
  } finally {
    cancelBusy.value = false
  }
}

// 行操作：重放诊断
function openReplayDialog(job: Job) {
  replayingJob.value = job
  replayDialogOpen.value = true
}

async function executeReplay(params: ReplayParams) {
  if (!replayingJob.value) return
  replayBusy.value = true
  try {
    const res = await api<{ id?: string, request_hash?: string }>(`/jobs/${encodeURIComponent(replayingJob.value.id)}/replay`, {
      method: 'POST',
      body: { options: toReplayOptions(params) }
    })
    replayDialogOpen.value = false
    const newId = res.id || res.request_hash
    if (newId) {
      await navigateTo(`/jobs/${newId}`)
    } else {
      await refresh()
    }
  } finally {
    replayBusy.value = false
  }
}

// 行操作：重试（可附加本次构建参数）
function openRetryDialog(job: Job) {
  retryingJob.value = job
  retryDialogOpen.value = true
}

async function executeRetry(params: ReplayParams) {
  if (!retryingJob.value) return
  replayBusy.value = true
  try {
    const request = (retryingJob.value.request ?? {}) as Record<string, unknown>
    const res = await api<{ id?: string, request_hash?: string }>('/replay', {
      method: 'POST',
      body: { ...request, options: toReplayOptions(params) }
    })
    retryDialogOpen.value = false
    const newId = res.id || res.request_hash
    if (newId) {
      await navigateTo(`/jobs/${newId}`)
    } else {
      await refresh()
    }
  } finally {
    replayBusy.value = false
  }
}

// 批量删除产物
async function executeBatchDelete() {
  deleteBusy.value = true
  try {
    for (const id of selectedIds.value) {
      try {
        await api(`/store/${encodeURIComponent(id)}`, { method: 'DELETE' })
      } catch {
        /* 忽略个别失败 */
      }
    }
    selectedIds.value.clear()
    deleteBatchDialogOpen.value = false
    await refresh()
  } finally {
    deleteBusy.value = false
  }
}

// 手机卡片上的耗时/排队文本
function queuedText(ms?: number) {
  return ms ? `${Math.round(ms / 1000)} 秒` : '—'
}
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <!-- 头部 -->
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">任务历史记录</h1>
        <p class="mt-1 text-sm text-muted">查询所有历史固件构建、诊断重放与产物留存</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <!-- 批量操作按钮 -->
        <UButton
          v-if="selectedIds.size > 0"
          color="error"
          variant="soft"
          icon="i-lucide-trash-2"
          class="min-h-10"
          @click="deleteBatchDialogOpen = true"
        >
          批量清理产物 ({{ selectedIds.size }})
        </UButton>

        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-refresh-cw"
          :loading="loadStatus === 'pending'"
          class="min-h-10"
          @click="() => refresh()"
        >
          刷新
        </UButton>
      </div>
    </div>

    <!-- 过滤器工具栏 -->
    <div class="flex flex-col gap-3 rounded-xl border border-default bg-elevated p-4 sm:flex-row sm:items-center">
      <!-- 状态筛选 -->
      <div class="w-full sm:w-40">
        <USelect
          v-model="statusFilter"
          :items="statuses"
          class="h-10 w-full"
        />
      </div>

      <!-- 关键字搜索 -->
      <div class="flex flex-1 items-center gap-2">
        <UInput
          v-model="searchKeyword"
          placeholder="搜索 Profile 或 Hash 前缀..."
          icon="i-lucide-search"
          class="h-10 w-full"
          @keydown.enter="onSearch"
        />
        <UButton color="neutral" variant="outline" class="min-h-10 shrink-0 whitespace-nowrap" @click="onSearch">
          查询
        </UButton>
      </div>
    </div>

    <!-- 错误态 -->
    <ErrorState
      v-if="error"
      title="任务列表获取失败"
      :description="error.message || '请检查网络连接后重试'"
      @retry="() => refresh()"
    />

    <template v-else>
      <!-- 桌面表格 -->
      <div class="hidden overflow-hidden rounded-xl border border-default bg-elevated md:block">
        <div class="overflow-x-auto">
          <table class="w-full min-w-[880px] text-left text-sm">
            <thead class="border-b border-default bg-muted/40 text-xs text-muted">
              <tr>
                <th class="w-12 px-4 py-3">
                  <input
                    type="checkbox"
                    :checked="isAllSelected"
                    class="size-4 cursor-pointer rounded border-default accent-primary"
                    @change="toggleSelectAll"
                  >
                </th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">状态</th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">任务 Hash</th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">Profile / 目标平台</th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">客户端</th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">排队时长</th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">构建耗时</th>
                <th class="whitespace-nowrap px-4 py-3 font-medium">创建时间</th>
                <th class="whitespace-nowrap px-4 py-3 text-right font-medium">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-default">
              <tr
                v-for="job in data?.items ?? []"
                :key="job.id"
                class="transition-colors hover:bg-muted/40"
              >
                <!-- 勾选框 -->
                <td class="px-4 py-3">
                  <input
                    type="checkbox"
                    :checked="selectedIds.has(job.id)"
                    class="size-4 cursor-pointer rounded border-default accent-primary"
                    @change="toggleSelectRow(job.id)"
                  >
                </td>

                <!-- 状态 -->
                <td class="px-4 py-3">
                  <StatusBadge :status="job.status" />
                </td>

                <!-- Hash -->
                <td class="px-4 py-3">
                  <HashCell :hash="job.id" />
                </td>

                <!-- 设备与目标 -->
                <td class="px-4 py-3">
                  <NuxtLink :to="`/jobs/${job.id}`" class="font-medium text-highlighted hover:underline">
                    {{ job.profile }}
                  </NuxtLink>
                  <div class="text-[11px] font-mono text-muted">
                    {{ job.distro || 'openwrt' }} · {{ job.version }} · {{ job.target }}
                  </div>
                </td>

                <!-- 客户端 -->
                <td class="px-4 py-3 text-muted">
                  {{ parseClient(job.client) }}
                </td>

                <!-- 排队时长 -->
                <td class="px-4 py-3 font-mono text-xs text-muted">
                  {{ queuedText(job.queued_ms) }}
                </td>

                <!-- 构建耗时 -->
                <td class="px-4 py-3">
                  <DurationText :started-at="job.started_at" :finished-at="job.finished_at" :duration-ms="job.duration_ms" />
                </td>

                <!-- 创建时间 -->
                <td class="whitespace-nowrap px-4 py-3 text-xs text-muted" :title="absoluteTime(job.enqueued_at)">
                  {{ relativeTime(job.enqueued_at) }}
                </td>

                <!-- 行操作栏 -->
                <td class="px-4 py-3 text-right whitespace-nowrap">
                  <div class="flex items-center justify-end gap-1">
                    <!-- 查看详情 -->
                    <UButton
                      :to="`/jobs/${job.id}`"
                      color="neutral"
                      variant="ghost"
                      size="sm"
                    >
                      详情
                    </UButton>

                    <!-- 取消（仅运行中或排队中） -->
                    <UButton
                      v-if="['queued', 'running'].includes(job.status)"
                      color="error"
                      variant="ghost"
                      size="sm"
                      @click="openCancelDialog(job.id)"
                    >
                      取消
                    </UButton>

                    <!-- 重试（仅失败或超时） -->
                    <UButton
                      v-if="['failed', 'timeout'].includes(job.status)"
                      color="warning"
                      variant="ghost"
                      size="sm"
                      @click="openRetryDialog(job)"
                    >
                      重试
                    </UButton>

                    <!-- 诊断重放 -->
                    <UButton
                      v-if="['failed', 'done'].includes(job.status)"
                      color="neutral"
                      variant="ghost"
                      size="sm"
                      @click="openReplayDialog(job)"
                    >
                      重放
                    </UButton>
                  </div>
                </td>
              </tr>

              <!-- 空态 -->
              <tr v-if="!data?.items || data.items.length === 0">
                <td colspan="9" class="p-12 text-center">
                  <EmptyState title="暂无符合条件的任务记录" description="可尝试修改状态筛选条件或清空搜索关键词" />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- 手机卡片列表 -->
      <div class="space-y-3 md:hidden">
        <label class="flex min-h-11 items-center gap-3 px-1 text-xs text-muted">
          <input
            type="checkbox"
            :checked="isAllSelected"
            class="size-4 cursor-pointer rounded border-default accent-primary"
            @change="toggleSelectAll"
          >
          <span>全选本页</span>
        </label>

        <div
          v-for="job in data?.items ?? []"
          :key="job.id"
          class="space-y-3 rounded-xl border border-default bg-elevated p-4"
        >
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 space-y-1.5">
              <div class="flex flex-wrap items-center gap-2">
                <StatusBadge :status="job.status" />
                <HashCell :hash="job.id" />
              </div>
              <NuxtLink :to="`/jobs/${job.id}`" class="block truncate text-sm font-semibold text-highlighted">
                {{ job.profile }}
              </NuxtLink>
              <p class="truncate font-mono text-[11px] text-muted">
                {{ job.distro || 'openwrt' }} · {{ job.version }} · {{ job.target }}
              </p>
            </div>
            <label class="flex size-11 shrink-0 items-center justify-center">
              <input
                type="checkbox"
                :checked="selectedIds.has(job.id)"
                class="size-4 cursor-pointer rounded border-default accent-primary"
                @change="toggleSelectRow(job.id)"
              >
            </label>
          </div>

          <div class="grid grid-cols-2 gap-x-4 gap-y-2 text-xs text-muted">
            <span class="flex min-w-0 items-center gap-1.5">
              <UIcon name="i-lucide-laptop" class="size-3.5 shrink-0" />
              <span class="truncate">{{ parseClient(job.client) }}</span>
            </span>
            <span class="flex min-w-0 items-center gap-1.5">
              <UIcon name="i-lucide-timer" class="size-3.5 shrink-0" />
              <DurationText :started-at="job.started_at" :finished-at="job.finished_at" :duration-ms="job.duration_ms" />
            </span>
            <span class="flex min-w-0 items-center gap-1.5">
              <UIcon name="i-lucide-hourglass" class="size-3.5 shrink-0" />
              <span class="truncate">排队 {{ queuedText(job.queued_ms) }}</span>
            </span>
            <span class="flex min-w-0 items-center gap-1.5" :title="absoluteTime(job.enqueued_at)">
              <UIcon name="i-lucide-calendar-clock" class="size-3.5 shrink-0" />
              <span class="truncate">{{ relativeTime(job.enqueued_at) }}</span>
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-2 border-t border-default pt-3">
            <UButton :to="`/jobs/${job.id}`" color="neutral" variant="outline" class="min-h-11 flex-1">
              详情
            </UButton>
            <UButton
              v-if="['queued', 'running'].includes(job.status)"
              color="error"
              variant="soft"
              class="min-h-11 flex-1"
              @click="openCancelDialog(job.id)"
            >
              取消
            </UButton>
            <UButton
              v-if="['failed', 'timeout'].includes(job.status)"
              color="warning"
              variant="soft"
              class="min-h-11 flex-1"
              @click="openRetryDialog(job)"
            >
              重试
            </UButton>
            <UButton
              v-if="['failed', 'done'].includes(job.status)"
              color="neutral"
              variant="ghost"
              class="min-h-11 flex-1"
              @click="openReplayDialog(job)"
            >
              重放
            </UButton>
          </div>
        </div>

        <div v-if="!data?.items || data.items.length === 0" class="rounded-xl border border-default bg-elevated">
          <EmptyState title="暂无符合条件的任务记录" description="可尝试修改状态筛选条件或清空搜索关键词" />
        </div>
      </div>
    </template>

    <!-- 分页器 -->
    <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
      <p class="text-xs text-muted">
        共 {{ data?.total ?? 0 }} 条任务记录 · 每页 {{ pageSize }} 条
      </p>
      <UPagination
        v-model:page="page"
        :total="data?.total ?? 0"
        :items-per-page="pageSize"
        :sibling-count="1"
        class="self-center sm:self-auto"
      />
    </div>

    <!-- 取消确认对话框 -->
    <ConfirmDialog
      v-model:open="cancelDialogOpen"
      title="取消构建任务"
      description="确定要取消此排队/运行中的构建吗？容器将被清理并释放槽位。"
      :loading="cancelBusy"
      @confirm="executeCancel"
      @cancel="cancelDialogOpen = false"
    />

    <!-- 批量删除产物对话框 -->
    <ConfirmDialog
      v-model:open="deleteBatchDialogOpen"
      title="批量删除构建产物"
      :description="`将永久删除选中的 ${selectedIds.size} 个任务的磁盘固件产物，释放磁盘空间。任务记录仍保留在数据库中。`"
      :items="Array.from(selectedIds)"
      :loading="deleteBusy"
      @confirm="executeBatchDelete"
      @cancel="deleteBatchDialogOpen = false"
    />

    <!-- 诊断重放参数 -->
    <ReplayOptionsDialog
      v-model:open="replayDialogOpen"
      title="发起诊断重放 (Replay)"
      description="基于相同构建参数重新启动，可单独指定本次任务的参数"
      :busy="replayBusy"
      :job-id="replayingJob?.id ?? ''"
      :defaults="diagnosticDefaults"
      @submit="executeReplay"
    />

    <!-- 重试参数 -->
    <ReplayOptionsDialog
      v-model:open="retryDialogOpen"
      title="重试构建"
      description="使用原请求重新构建，可为本次任务单独指定参数"
      :busy="replayBusy"
      :job-id="retryingJob?.id ?? ''"
      :defaults="retryDefaults"
      @submit="executeRetry"
    />
  </div>
</template>
