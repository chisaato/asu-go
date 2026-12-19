<script setup lang="ts">
import type { SettingsData } from '~/composables/useSettings'

const props = defineProps<{
  settings: SettingsData | null
  currentUser: string
  probing: boolean
}>()

const emit = defineEmits<{
  probe: []
  logout: []
}>()

const environmentRows = computed(() => {
  if (!props.settings) return []
  return [
    { label: 'HTTP 监听地址', value: props.settings.server.listen },
    { label: '数据目录', value: props.settings.storage.data_dir },
    { label: '日志输出', value: `${props.settings.server.log_level} · ${props.settings.server.log_format}` },
    { label: '默认发行版', value: props.settings.build.default_distro },
    { label: '并发构建槽位', value: `${props.settings.runner.concurrency} 个` },
    { label: '元数据驱动', value: props.settings.storage.driver },
    { label: 'CORS 来源', value: props.settings.server.cors_origins.join(', ') || '同源' }
  ]
})
</script>

<template>
  <div id="runtime" class="scroll-mt-24 space-y-6">
    <!-- 容器执行引擎 -->
    <section v-if="settings" class="rounded-xl border border-default bg-elevated/50">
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
          class="min-h-11 sm:min-h-9"
          @click="emit('probe')"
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
    <section v-if="settings" class="rounded-xl border border-default bg-elevated/50">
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
          class="mt-4 min-h-11 sm:min-h-9"
          @click="emit('logout')"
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
  </div>
</template>
