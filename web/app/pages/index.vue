<script setup lang="ts">
import { formatBytes, parseClient } from '~/utils/format'
import { stageInfo } from '~/utils/stages'
import { relativeTime } from '~/utils/jobs'

const api = useAdminApi()
const { overview, loading, error, refresh } = useOverview()
const { on: onEvent } = useEventStream()

// 终止任务对话框状态
const cancelDialogOpen = ref(false)
const cancelingJobId = ref<string | null>(null)
const cancelingBusy = ref(false)

function confirmCancel(id: string) {
  cancelingJobId.value = id
  cancelDialogOpen.value = true
}

async function executeCancel() {
  if (!cancelingJobId.value) return
  cancelingBusy.value = true
  try {
    await api(`/jobs/${encodeURIComponent(cancelingJobId.value)}/cancel`, { method: 'POST' })
    cancelDialogOpen.value = false
    cancelingJobId.value = null
    await refresh()
  } catch {
    /* 忽略 */
  } finally {
    cancelingBusy.value = false
  }
}

onMounted(() => {
  void refresh()
  // 订阅事件流
  onEvent('job.created', () => { void refresh() })
  onEvent('job.updated', () => { void refresh() })
  onEvent('job.finished', () => { void refresh() })
  onEvent('overview', () => { void refresh() })
})
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <!-- 页头 -->
    <div class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">集群仪表盘</h1>
        <p class="mt-1 text-sm text-muted">监控当前固件构建排队、槽位并发与引擎健康度</p>
      </div>
      <div class="flex items-center gap-2 self-start sm:self-auto">
        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-refresh-cw"
          :loading="loading"
          class="min-h-10"
          @click="refresh"
        >
          刷新概览
        </UButton>
        <UButton
          to="/build"
          color="primary"
          icon="i-lucide-plus"
          class="min-h-10"
        >
          新建构建
        </UButton>
      </div>
    </div>

    <!-- 错误态 -->
    <ErrorState
      v-if="error"
      title="仪表盘加载失败"
      :description="error"
      @retry="refresh"
    />

    <template v-else>
      <!-- 顶部指标卡栅格 (6张，移动端2列、平板3列、桌面6列) -->
      <div class="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-6">
        <!-- 1. 并发槽位 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">并发槽位</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-cpu" class="size-4" />
            </div>
          </div>
          <div class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
            {{ overview?.slots?.running ?? 0 }}
            <span class="text-xs font-normal text-muted sm:text-sm">/ {{ overview?.slots?.max ?? 4 }}</span>
          </div>
          <p class="mt-1 truncate text-xs text-muted">
            {{ (overview?.slots?.running ?? 0) > 0 ? `${overview?.slots?.running} 个槽位占用中` : '所有槽位空闲' }}
          </p>
        </div>

        <!-- 2. 排队中 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">排队任务</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-hourglass" class="size-4" />
            </div>
          </div>
          <div class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
            {{ overview?.queued ?? 0 }}
          </div>
          <p class="mt-1 truncate text-xs text-muted">
            等待 Worker 槽位空出
          </p>
        </div>

        <!-- 3. 今日构建与成功率 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">今日构建</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-activity" class="size-4" />
            </div>
          </div>
          <div class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
            {{ overview?.today?.total ?? 0 }}
          </div>
          <p class="mt-1 flex items-center gap-1 truncate text-xs text-muted">
            <UIcon name="i-lucide-check" class="size-3 shrink-0" />
            <span>成功率 {{ overview?.today?.total ? Math.round(((overview?.today?.success ?? 0) / overview.today.total) * 100) : 100 }}%</span>
          </p>
        </div>

        <!-- 4. 失败/异常 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">近 24h 失败</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-alert-circle" class="size-4" />
            </div>
          </div>
          <div
            class="mt-2 font-mono text-xl font-semibold tracking-tight sm:text-2xl"
            :class="(overview?.today?.failed ?? 0) > 0 ? 'text-error' : 'text-highlighted'"
          >
            {{ overview?.today?.failed ?? 0 }}
          </div>
          <p class="mt-1 truncate text-xs text-muted">
            {{ (overview?.today?.failed ?? 0) > 0 ? '需要管理员排查' : '运行状态良好' }}
          </p>
        </div>

        <!-- 5. 磁盘占用 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">产物占用</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-hard-drive" class="size-4" />
            </div>
          </div>
          <div class="mt-2 truncate font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
            {{ formatBytes(overview?.disk?.used_bytes) }}
          </div>
          <p class="mt-1 truncate text-xs text-muted">
            剩余: {{ formatBytes(overview?.disk?.free_bytes) }}
          </p>
        </div>

        <!-- 6. 容器引擎 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">容器引擎</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-container" class="size-4" />
            </div>
          </div>
          <div class="mt-2 flex items-baseline gap-2 truncate text-lg font-semibold capitalize tracking-tight text-highlighted sm:text-xl">
            <span class="truncate font-mono">{{ overview?.engine?.type || 'Podman' }}</span>
            <span class="truncate font-mono text-xs font-normal text-muted">{{ overview?.engine?.version || '' }}</span>
          </div>
          <p class="mt-1 flex items-center gap-1.5 truncate text-xs text-muted">
            <span class="inline-block size-2 shrink-0 rounded-full bg-success" />
            <span>{{ overview?.engine?.latency_ms ?? 1 }}ms · {{ overview?.engine?.containers ?? 0 }} 容器</span>
          </p>
        </div>
      </div>

      <!-- 核心区域：运行中的构建 (Active Builds) -->
      <section class="space-y-3">
        <div class="flex items-center justify-between gap-3">
          <div class="flex items-center gap-2">
            <h2 class="text-sm font-semibold text-highlighted">正在运行的构建</h2>
            <UBadge v-if="overview?.active?.length" color="info" variant="subtle" size="sm">
              {{ overview.active.length }} 个活跃
            </UBadge>
          </div>
          <NuxtLink to="/jobs?status=running" class="flex items-center gap-1 text-xs font-medium text-muted hover:text-default">
            <span>任务列表</span>
            <UIcon name="i-lucide-arrow-right" class="size-3.5" />
          </NuxtLink>
        </div>

        <!-- 运行任务列表卡片 -->
        <div v-if="overview?.active && overview.active.length > 0" class="space-y-3">
          <div
            v-for="job in overview.active"
            :key="job.id"
            class="rounded-xl border border-default bg-elevated p-4 sm:p-5"
          >
            <div class="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
              <!-- 左侧基本信息 -->
              <div class="min-w-0 flex-1 space-y-3">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-sm font-semibold text-highlighted">{{ job.profile }}</span>
                  <UBadge color="neutral" variant="subtle" size="sm" class="font-mono">
                    {{ job.distro || 'openwrt' }} · {{ job.version }} · {{ job.target }}
                  </UBadge>
                  <HashCell :hash="job.id" />
                </div>

                <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted">
                  <span class="flex items-center gap-1">
                    <UIcon name="i-lucide-laptop" class="size-3.5" />
                    <span>{{ parseClient(job.client) }}</span>
                  </span>
                  <span class="flex items-center gap-1">
                    <DurationText :started-at="job.started_at" />
                  </span>
                  <span class="flex items-center gap-1">
                    <UIcon name="i-lucide-layers" class="size-3.5" />
                    <span>{{ stageInfo(job.stage).label }}</span>
                  </span>
                </div>

                <!-- 进度条 -->
                <div class="max-w-xl">
                  <UProgress :value="stageInfo(job.stage).percent" color="primary" class="h-1.5" />
                </div>
              </div>

              <!-- 右侧快捷操作按钮 -->
              <div class="flex items-center gap-2 md:shrink-0">
                <UButton
                  :to="`/jobs/${job.id}`"
                  color="primary"
                  variant="soft"
                  size="sm"
                  icon="i-lucide-terminal"
                  class="min-h-10 flex-1 md:min-h-0 md:flex-none"
                >
                  控制台
                </UButton>
                <UButton
                  color="error"
                  variant="soft"
                  size="sm"
                  icon="i-lucide-square"
                  class="min-h-10 flex-1 md:min-h-0 md:flex-none"
                  @click="confirmCancel(job.id)"
                >
                  终止
                </UButton>
              </div>
            </div>
          </div>
        </div>

        <div v-else class="rounded-xl border border-default bg-elevated p-8 text-center">
          <UIcon name="i-lucide-check-circle" class="mx-auto mb-2 size-6 text-muted" />
          <p class="text-sm text-muted">当前暂无运行中的构建任务，所有 Worker 槽位空闲中</p>
        </div>
      </section>

      <!-- 双栏布局：排队中任务 & 近期完成 -->
      <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <!-- 排队队列 -->
        <section class="space-y-3">
          <div class="flex items-center justify-between gap-3">
            <h2 class="text-sm font-semibold text-highlighted">
              排队等待中 <span class="font-normal text-muted">({{ overview?.queue?.length ?? 0 }})</span>
            </h2>
            <NuxtLink to="/jobs?status=queued" class="text-xs text-muted hover:text-default">查看全部</NuxtLink>
          </div>

          <div v-if="overview?.queue && overview.queue.length > 0" class="overflow-hidden rounded-xl border border-default bg-elevated">
            <div class="overflow-x-auto">
              <table class="w-full min-w-[480px] text-left text-sm">
                <thead class="border-b border-default bg-muted/40 text-xs text-muted">
                  <tr>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">位置</th>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">设备 / 目标</th>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">任务 Hash</th>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">入队时间</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="(job, index) in overview.queue" :key="job.id" class="transition-colors hover:bg-muted/40">
                    <td class="px-4 py-3 font-mono font-medium text-highlighted">#{{ index + 1 }}</td>
                    <td class="px-4 py-3 font-medium">{{ job.profile }} <span class="text-muted">({{ job.target }})</span></td>
                    <td class="px-4 py-3"><HashCell :hash="job.id" /></td>
                    <td class="px-4 py-3 text-muted">{{ relativeTime(job.enqueued_at) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
          <div v-else class="rounded-xl border border-default bg-elevated p-8 text-center text-sm text-muted">
            队列为空，无排队请求
          </div>
        </section>

        <!-- 近期完成 -->
        <section class="space-y-3">
          <div class="flex items-center justify-between gap-3">
            <h2 class="text-sm font-semibold text-highlighted">
              近期完成 <span class="font-normal text-muted">(最近 10 条)</span>
            </h2>
            <NuxtLink to="/jobs" class="text-xs text-muted hover:text-default">历史记录</NuxtLink>
          </div>

          <div v-if="overview?.recent && overview.recent.length > 0" class="overflow-hidden rounded-xl border border-default bg-elevated">
            <div class="overflow-x-auto">
              <table class="w-full min-w-[540px] text-left text-sm">
                <thead class="border-b border-default bg-muted/40 text-xs text-muted">
                  <tr>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">状态</th>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">设备 / 目标</th>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">耗时</th>
                    <th class="whitespace-nowrap px-4 py-3 font-medium">完成时间</th>
                    <th class="whitespace-nowrap px-4 py-3 text-right font-medium">操作</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="job in overview.recent" :key="job.id" class="transition-colors hover:bg-muted/40">
                    <td class="px-4 py-3"><StatusBadge :status="job.status" /></td>
                    <td class="px-4 py-3">
                      <NuxtLink :to="`/jobs/${job.id}`" class="font-medium text-highlighted hover:underline">
                        {{ job.profile }}
                      </NuxtLink>
                      <div class="text-[11px] font-mono text-muted">{{ job.target }} · {{ job.version }}</div>
                    </td>
                    <td class="px-4 py-3"><DurationText :started-at="job.started_at" :finished-at="job.finished_at" :duration-ms="job.duration_ms" /></td>
                    <td class="whitespace-nowrap px-4 py-3 text-xs text-muted">{{ relativeTime(job.finished_at) }}</td>
                    <td class="whitespace-nowrap px-4 py-3 text-right">
                      <UButton :to="`/jobs/${job.id}`" color="neutral" variant="ghost" size="sm">
                        详情
                      </UButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
          <div v-else class="rounded-xl border border-default bg-elevated p-8 text-center text-sm text-muted">
            暂无近期完成记录
          </div>
        </section>
      </div>
    </template>

    <!-- 终止确认对话框 -->
    <ConfirmDialog
      v-model:open="cancelDialogOpen"
      title="终止构建任务"
      description="确定要强制终止该构建任务吗？容器将被立即销毁并释放构建槽位。"
      confirm-text="确认终止"
      :loading="cancelingBusy"
      @confirm="executeCancel"
      @cancel="cancelDialogOpen = false"
    />
  </div>
</template>
