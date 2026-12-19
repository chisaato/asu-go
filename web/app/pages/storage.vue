<script setup lang="ts">
import { formatBytes } from '~/utils/format'
import { relativeTime, absoluteTime } from '~/utils/jobs'

const {
  overview,
  artifacts,
  loading,
  error,
  fetchOverview,
  fetchArtifacts,
  cleanStorage,
  deleteArtifact
} = useStorage()

// 清理弹窗与 dry-run 状态
type CleanScope = 'expired' | 'failed' | 'orphans'
const cleanDialogOpen = ref(false)
const currentScope = ref<CleanScope>('expired')
const dryRunResult = ref<{ items: number, bytes: number } | null>(null)
const dryRunLoading = ref(false)
const executingClean = ref(false)

const scopeTitles: Record<CleanScope, string> = {
  expired: '清理过期固件产物',
  failed: '清理失败构建残留',
  orphans: '清理孤儿工作目录'
}

const scopeDescriptions: Record<CleanScope, string> = {
  expired: '根据 TTL 策略，清理已超过保留期限的产物。',
  failed: '清理由于构建异常、失败或中断留下的未完成文件。',
  orphans: '清理无关联数据库任务的无主临时目录。'
}

async function startCleanFlow(scope: CleanScope) {
  currentScope.value = scope
  dryRunResult.value = null
  cleanDialogOpen.value = true
  dryRunLoading.value = true
  try {
    dryRunResult.value = await cleanStorage(scope, true)
  } finally {
    dryRunLoading.value = false
  }
}

async function confirmExecuteClean() {
  executingClean.value = true
  try {
    await cleanStorage(currentScope.value, false)
    cleanDialogOpen.value = false
    await Promise.all([fetchOverview(), fetchArtifacts()])
  } finally {
    executingClean.value = false
  }
}

// 单个产物删除
const deleteItemHash = ref<string | null>(null)
const deleteDialogOpen = ref(false)
const deleting = ref(false)

function confirmDeleteItem(hash: string) {
  deleteItemHash.value = hash
  deleteDialogOpen.value = true
}

async function executeDeleteItem() {
  if (!deleteItemHash.value) return
  deleting.value = true
  try {
    await deleteArtifact(deleteItemHash.value)
    deleteDialogOpen.value = false
    deleteItemHash.value = null
    await Promise.all([fetchOverview(), fetchArtifacts()])
  } finally {
    deleting.value = false
  }
}

// 展开查看文件清单
const expandedRows = ref<Set<string>>(new Set())
function toggleExpand(hash: string) {
  if (expandedRows.value.has(hash)) {
    expandedRows.value.delete(hash)
  } else {
    expandedRows.value.add(hash)
  }
}

onMounted(() => {
  void fetchOverview()
  void fetchArtifacts()
})
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <!-- 头部 -->
    <div class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">存储与产物自治</h1>
        <p class="mt-1 text-sm text-muted">监控磁盘占用，根据 TTL 策略自动或手动清理过期固件与残留</p>
      </div>

      <div class="flex items-center gap-2 self-start sm:self-auto">
        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-refresh-cw"
          :loading="loading"
          class="min-h-10"
          @click="() => { fetchOverview(); fetchArtifacts(); }"
        >
          刷新
        </UButton>
      </div>
    </div>

    <!-- 错误态 -->
    <ErrorState
      v-if="error"
      title="获取存储信息失败"
      :description="error"
      @retry="() => { fetchOverview(); fetchArtifacts(); }"
    />

    <template v-else>
      <!-- 概览卡片 (4张) -->
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <!-- 1. 产物总占用 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">固件产物总占用</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-folder-archive" class="size-4" />
            </div>
          </div>
          <div class="mt-2 font-mono text-2xl font-semibold tracking-tight text-highlighted sm:text-3xl">
            {{ formatBytes(overview?.artifacts?.bytes) }}
          </div>
          <p class="mt-1 truncate text-xs text-muted">
            共计 {{ overview?.artifacts?.count ?? 0 }} 个构建产物包
          </p>
        </div>

        <!-- 2. 孤儿与临时占用 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">孤儿与残留目录</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-trash" class="size-4" />
            </div>
          </div>
          <div
            class="mt-2 font-mono text-2xl font-semibold tracking-tight sm:text-3xl"
            :class="(overview?.orphans?.bytes ?? 0) > 0 ? 'text-warning' : 'text-highlighted'"
          >
            {{ formatBytes(overview?.orphans?.bytes) }}
          </div>
          <p class="mt-1 truncate text-xs text-muted">
            检测到 {{ overview?.orphans?.count ?? 0 }} 个无主残留目录
          </p>
        </div>

        <!-- 3. 最近一次清理 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">最近清理活动</span>
            <div class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted">
              <UIcon name="i-lucide-sparkles" class="size-4" />
            </div>
          </div>
          <div class="mt-2 truncate text-lg font-semibold tracking-tight text-highlighted sm:text-xl" :class="overview?.last_clean ? 'font-mono' : ''">
            {{ overview?.last_clean ? relativeTime(overview.last_clean.at) : '暂无清理记录' }}
          </div>
          <p v-if="overview?.last_clean" class="mt-1 truncate text-xs text-muted">
            释放了 {{ formatBytes(overview.last_clean.freed_bytes) }} ({{ overview.last_clean.removed }} 项)
          </p>
          <p v-else class="mt-1 text-xs text-muted">尚未触发自动化清理</p>
        </div>

        <!-- 4. 清理操作入口 -->
        <div class="flex flex-col justify-between rounded-xl border border-default bg-elevated p-4 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-xs font-medium text-muted">快速清理操作</span>
            <UIcon name="i-lucide-sliders" class="size-4 shrink-0 text-muted" />
          </div>
          <div class="mt-3 flex flex-wrap gap-2">
            <UButton
              color="neutral"
              variant="outline"
              icon="i-lucide-clock"
              class="min-h-10 flex-1"
              @click="startCleanFlow('expired')"
            >
              清理过期
            </UButton>
            <UButton
              color="neutral"
              variant="outline"
              icon="i-lucide-alert-triangle"
              class="min-h-10 flex-1"
              @click="startCleanFlow('failed')"
            >
              清理失败
            </UButton>
            <UButton
              color="neutral"
              variant="outline"
              icon="i-lucide-folder-x"
              class="min-h-10 flex-1"
              @click="startCleanFlow('orphans')"
            >
              清理孤儿
            </UButton>
          </div>
          <p class="mt-2 text-xs text-muted">根据保留策略即时回收</p>
        </div>
      </div>

      <!-- TTL 策略卡 -->
      <div class="overflow-hidden rounded-xl border border-default bg-elevated">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-default px-4 py-3 sm:px-5">
          <div class="flex items-center gap-2.5">
            <div class="rounded-md bg-muted p-2 text-muted">
              <UIcon name="i-lucide-hourglass" class="size-4" />
            </div>
            <div>
              <h2 class="text-sm font-semibold text-highlighted">生命周期保留策略 (TTL Policy)</h2>
              <p class="mt-0.5 text-xs text-muted">监控服务根据此策略自动定时轮询与回收磁盘产物</p>
            </div>
          </div>
          <UBadge color="neutral" variant="subtle" size="sm" class="font-mono">
            只读策略 · 配置文件生效
          </UBadge>
        </div>

        <div class="p-4 sm:p-5">
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <!-- 1. 通用默认保留期 -->
            <div class="rounded-lg bg-muted/40 p-4">
              <div class="flex items-center gap-2 text-xs font-medium text-muted">
                <UIcon name="i-lucide-clock" class="size-4 shrink-0" />
                <span class="truncate">通用默认保留期</span>
              </div>
              <p class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
                {{ overview?.ttl?.defaults || '7d' }}
              </p>
              <p class="mt-1 text-xs text-muted">未声明类型的普通构建镜像</p>
            </div>

            <!-- 2. 版本化镜像保留期 -->
            <div class="rounded-lg bg-muted/40 p-4">
              <div class="flex items-center gap-2 text-xs font-medium text-muted">
                <UIcon name="i-lucide-shield-check" class="size-4 shrink-0" />
                <span class="truncate">版本化镜像保留期</span>
              </div>
              <p class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
                {{ overview?.ttl?.versioned || '30d' }}
              </p>
              <p class="mt-1 text-xs text-muted">正式版 Release 固件长期留存</p>
            </div>

            <!-- 3. 失败任务残留清理 -->
            <div class="rounded-lg bg-muted/40 p-4">
              <div class="flex items-center gap-2 text-xs font-medium text-muted">
                <UIcon name="i-lucide-alert-triangle" class="size-4 shrink-0" />
                <span class="truncate">失败任务残留清理</span>
              </div>
              <p class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
                {{ overview?.ttl?.failed || '1d' }}
              </p>
              <p class="mt-1 text-xs text-muted">超时或失败任务产物快速回收</p>
            </div>

            <!-- 4. 诊断容器保留 -->
            <div class="rounded-lg bg-muted/40 p-4">
              <div class="flex items-center gap-2 text-xs font-medium text-muted">
                <UIcon name="i-lucide-container" class="size-4 shrink-0" />
                <span class="truncate">诊断容器保留期</span>
              </div>
              <p class="mt-2 font-mono text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
                {{ overview?.ttl?.purge_at || '24h' }}
              </p>
              <p class="mt-1 text-xs text-muted">保留失败容器以便命令行调试</p>
            </div>
          </div>
        </div>
      </div>

      <!-- 产物列表表格 -->
      <section class="space-y-3">
        <h2 class="text-sm font-semibold text-highlighted">磁盘固件产物列表</h2>

        <div class="overflow-hidden rounded-xl border border-default bg-elevated">
          <div class="overflow-x-auto">
            <table class="w-full min-w-[760px] text-left text-sm">
              <thead class="border-b border-default bg-muted/40 text-xs text-muted">
                <tr>
                  <th class="w-12 px-4 py-3" />
                  <th class="whitespace-nowrap px-4 py-3 font-medium">Profile / 设备型号</th>
                  <th class="whitespace-nowrap px-4 py-3 font-medium">发行版 / 目标</th>
                  <th class="whitespace-nowrap px-4 py-3 font-medium">产物大小</th>
                  <th class="whitespace-nowrap px-4 py-3 font-medium">文件数</th>
                  <th class="whitespace-nowrap px-4 py-3 font-medium">生成时间</th>
                  <th class="whitespace-nowrap px-4 py-3 font-medium">过期时间</th>
                  <th class="whitespace-nowrap px-4 py-3 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-default">
                <template v-for="item in artifacts" :key="item.request_hash">
                  <tr class="transition-colors hover:bg-muted/40">
                    <!-- 展开按钮 -->
                    <td class="px-4 py-3">
                      <button
                        type="button"
                        class="flex size-8 items-center justify-center rounded-md text-muted hover:bg-muted hover:text-default cursor-pointer"
                        :title="expandedRows.has(item.request_hash) ? '收起文件清单' : '展开文件清单'"
                        @click="toggleExpand(item.request_hash)"
                      >
                        <UIcon
                          :name="expandedRows.has(item.request_hash) ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'"
                          class="size-4"
                        />
                      </button>
                    </td>

                    <!-- 设备型号 -->
                    <td class="px-4 py-3 font-medium text-highlighted">
                      {{ item.profile }}
                      <div class="font-mono text-[11px] font-normal text-muted">{{ item.request_hash }}</div>
                    </td>

                    <!-- 发行版 -->
                    <td class="px-4 py-3 text-xs text-muted">
                      {{ item.distro }} · {{ item.version }} · {{ item.target }}
                    </td>

                    <!-- 大小 -->
                    <td class="px-4 py-3 font-mono text-xs font-medium text-highlighted">
                      {{ formatBytes(item.bytes) }}
                    </td>

                    <!-- 文件数 -->
                    <td class="px-4 py-3 font-mono text-xs text-muted">
                      {{ item.files.length }} 个文件
                    </td>

                    <!-- 生成时间 -->
                    <td class="whitespace-nowrap px-4 py-3 text-xs text-muted" :title="absoluteTime(item.created_at)">
                      {{ relativeTime(item.created_at) }}
                    </td>

                    <!-- 过期时间 -->
                    <td class="whitespace-nowrap px-4 py-3 text-xs text-muted" :title="absoluteTime(item.expires_at)">
                      {{ item.expires_at ? relativeTime(item.expires_at) : '永久保留' }}
                    </td>

                    <!-- 操作 -->
                    <td class="px-4 py-3 text-right">
                      <UButton
                        color="error"
                        variant="ghost"
                        size="sm"
                        icon="i-lucide-trash-2"
                        @click="confirmDeleteItem(item.request_hash)"
                      >
                        删除
                      </UButton>
                    </td>
                  </tr>

                  <!-- 展开的详细文件清单 -->
                  <tr v-if="expandedRows.has(item.request_hash)" class="bg-muted/40">
                    <td colspan="8" class="px-4 py-4 sm:pl-16">
                      <p class="mb-2 text-xs font-medium text-muted">包含的文件清单：</p>
                      <ul class="space-y-1 font-mono text-xs">
                        <li v-for="file in item.files" :key="file" class="flex items-center gap-2">
                          <UIcon name="i-lucide-file-archive" class="size-3.5 shrink-0 text-muted" />
                          <NuxtLink
                            :to="`/store/${item.request_hash}/${file}`"
                            target="_blank"
                            class="truncate text-default hover:text-highlighted hover:underline"
                          >
                            {{ file }}
                          </NuxtLink>
                        </li>
                      </ul>
                    </td>
                  </tr>
                </template>

                <!-- 空态 -->
                <tr v-if="artifacts.length === 0">
                  <td colspan="8" class="p-12 text-center">
                    <EmptyState title="暂无固件产物记录" description="所有构建产物已清理或尚未产生" />
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </template>

    <!-- 清理预演与确认弹窗 (Dry Run) -->
    <UModal v-model:open="cleanDialogOpen" :title="scopeTitles[currentScope]">
      <template #body>
        <div class="space-y-4">
          <p class="text-sm text-muted">{{ scopeDescriptions[currentScope] }}</p>

          <div v-if="dryRunLoading" class="py-6 text-center text-muted">
            <UIcon name="i-lucide-loader-2" class="mx-auto mb-2 size-6 animate-spin text-primary" />
            <p class="text-sm">正在分析磁盘占用与预估释放空间 (Dry Run)…</p>
          </div>

          <div v-else-if="dryRunResult" class="space-y-2 rounded-lg bg-muted/40 p-4">
            <h4 class="text-sm font-semibold text-highlighted">预演清理结果：</h4>
            <div class="flex items-center justify-between gap-4 text-sm">
              <span class="text-muted">预计删除条目数：</span>
              <span class="font-mono font-semibold">{{ dryRunResult.items }} 项</span>
            </div>
            <div class="flex items-center justify-between gap-4 text-sm">
              <span class="text-muted">预计释放磁盘空间：</span>
              <span class="font-mono font-semibold text-success">{{ formatBytes(dryRunResult.bytes) }}</span>
            </div>
          </div>
        </div>
      </template>

      <template #footer>
        <div class="flex w-full items-center justify-end gap-2">
          <UButton color="neutral" variant="ghost" :disabled="executingClean" class="min-h-10" @click="cleanDialogOpen = false">
            取消
          </UButton>
          <UButton
            color="error"
            :loading="executingClean"
            :disabled="dryRunLoading || dryRunResult?.items === 0"
            class="min-h-10"
            @click="confirmExecuteClean"
          >
            确认立即清理
          </UButton>
        </div>
      </template>
    </UModal>

    <!-- 单个产物删除对话框 -->
    <ConfirmDialog
      v-model:open="deleteDialogOpen"
      title="删除产物"
      description="确定要彻底删除该任务对应的固件镜像文件吗？删除后文件不可恢复。"
      :loading="deleting"
      @confirm="executeDeleteItem"
      @cancel="deleteDialogOpen = false"
    />
  </div>
</template>
