<script setup lang="ts">
import type { ReplayParams } from '~/utils/jobs'

const props = withDefaults(defineProps<{
  open: boolean
  busy?: boolean
  title?: string
  description?: string
  jobId?: string
  defaults?: Partial<ReplayParams>
}>(), {
  busy: false,
  title: '任务参数',
  description: '为本次任务单独指定参数，留空项沿用默认值',
  jobId: '',
  defaults: () => ({})
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  submit: [params: ReplayParams]
}>()

function blank(): ReplayParams {
  return { job_timeout: '', verbose: false, keep_container: false, image_tag: '', pull_policy: '', skip_limits: false }
}

const params = reactive<ReplayParams>(blank())

watch(() => props.open, (open) => {
  if (!open) return
  Object.assign(params, blank(), props.defaults ?? {})
})

function close() {
  emit('update:open', false)
}

function submit() {
  emit('submit', { ...params })
}
</script>

<template>
  <UModal
    :open="open"
    :title="title"
    :description="description"
    @update:open="emit('update:open', $event)"
  >
    <template #body>
      <div class="space-y-4">
        <div v-if="jobId" class="rounded-lg bg-muted/40 p-3 text-xs">
          <span class="text-muted">任务：</span><span class="break-all font-mono">{{ jobId }}</span>
        </div>

        <label class="block">
          <span class="mb-1.5 block text-sm font-medium text-default">本次构建超时</span>
          <UInput v-model="params.job_timeout" placeholder="例如 30m、1h（留空用全局设置）" class="h-10 w-full" />
          <span class="mt-1 block text-xs text-muted">Go duration 格式，仅作用于本次构建</span>
        </label>

        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <USwitch v-model="params.verbose" label="详细日志 (verbose)" />
          <USwitch v-model="params.keep_container" label="失败时保留容器" />
          <USwitch v-model="params.skip_limits" label="跳过参数限制校验" />
        </div>

        <label class="block">
          <span class="mb-1.5 block text-sm font-medium text-default">镜像 Tag 覆盖（可选）</span>
          <UInput v-model="params.image_tag" placeholder="例如 24.10.0" class="h-10 w-full" />
        </label>

        <label class="block">
          <span class="mb-1.5 block text-sm font-medium text-default">镜像拉取策略</span>
          <USelect
            v-model="params.pull_policy"
            :items="[
              { label: '默认（不覆盖）', value: '' },
              { label: 'missing', value: 'missing' },
              { label: 'always', value: 'always' },
              { label: 'never', value: 'never' }
            ]"
            value-key="value"
            class="w-full"
          />
        </label>
      </div>
    </template>
    <template #footer>
      <div class="flex w-full items-center justify-end gap-2">
        <UButton color="neutral" variant="ghost" :disabled="busy" class="min-h-10" @click="close">取消</UButton>
        <UButton color="primary" :loading="busy" class="min-h-10" @click="submit">提交</UButton>
      </div>
    </template>
  </UModal>
</template>
