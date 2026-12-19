<script setup lang="ts">
import type { StartupState } from '~/utils/registry'

defineProps<{
  startup: StartupState | null
  error?: string | null
  loading?: boolean
}>()

const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <section id="startup" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
    <header class="flex items-start gap-3 border-b border-default p-4 sm:p-5">
      <div class="rounded-md bg-muted p-2 text-muted">
        <UIcon name="i-lucide-power" class="size-4" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-sm font-semibold text-highlighted">启动期配置</h2>
          <UBadge color="neutral" variant="subtle" size="sm" class="rounded-md">只读</UBadge>
        </div>
        <p class="mt-1 text-xs text-muted">当前进程实际使用的启动期配置，只读。</p>
      </div>
    </header>

    <div class="flex items-start gap-2 border-b border-default bg-warning/5 px-4 py-3 text-xs text-muted sm:px-5">
      <UIcon name="i-lucide-info" class="mt-0.5 size-3.5 shrink-0 text-warning" />
      <p>{{ startup?.note || '以下配置在启动时读取，修改需编辑 YAML 配置文件并重启服务。' }}</p>
    </div>

    <div v-if="loading && !startup" class="flex items-center gap-2 px-4 py-5 text-sm text-muted sm:px-5">
      <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" />
      正在读取启动期配置…
    </div>

    <div v-else-if="error" class="flex flex-col items-start gap-3 px-4 py-5 sm:flex-row sm:items-center sm:justify-between sm:px-5">
      <p class="text-xs text-error">{{ error }}</p>
      <UButton color="neutral" variant="outline" size="sm" icon="i-lucide-refresh-cw" class="min-h-11 sm:min-h-9" @click="emit('retry')">
        重试
      </UButton>
    </div>

    <dl v-else-if="startup" class="divide-y divide-default">
      <div
        v-for="entry in startup.entries"
        :key="entry.label"
        class="flex flex-col gap-1 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-5"
      >
        <dt class="flex shrink-0 items-center gap-2 text-xs text-muted">
          {{ entry.label }}
          <UIcon v-if="entry.secret" name="i-lucide-lock" class="size-3 text-dimmed" />
        </dt>
        <dd class="min-w-0 break-all font-mono text-xs text-default sm:text-right">{{ entry.value || '未设置' }}</dd>
      </div>
    </dl>
  </section>
</template>
