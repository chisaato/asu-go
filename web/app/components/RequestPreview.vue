<script setup lang="ts">
import { prettyJSON } from '~/utils/jobs'

const props = defineProps<{
  requestData: Record<string, unknown>
  requestHash?: string
}>()

const emit = defineEmits<{
  import: [data: Record<string, unknown>]
}>()

const copied = ref(false)
const showImportModal = ref(false)
const importText = ref('')
const importError = ref('')

const jsonText = computed(() => prettyJSON(props.requestData))

async function copyJson() {
  try {
    await navigator.clipboard.writeText(jsonText.value)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1500)
  } catch {
    /* 忽略 */
  }
}

function handleImport() {
  importError.value = ''
  try {
    const parsed = JSON.parse(importText.value)
    if (typeof parsed !== 'object' || parsed === null) {
      importError.value = '无效的 JSON 对象'
      return
    }
    emit('import', parsed as Record<string, unknown>)
    showImportModal.value = false
    importText.value = ''
  } catch {
    importError.value = 'JSON 格式解析失败，请检查语法'
  }
}
</script>

<template>
  <div class="space-y-3">
    <!-- 头部工具栏 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <span class="text-sm font-semibold text-highlighted">请求 JSON 预览</span>
        <HashCell v-if="props.requestHash" :hash="props.requestHash" />
      </div>
      <div class="flex items-center gap-2">
        <UButton color="neutral" variant="ghost" size="sm" icon="i-lucide-file-input" class="min-h-10 sm:min-h-0" @click="showImportModal = true">
          导入 JSON
        </UButton>
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          :icon="copied ? 'i-lucide-check' : 'i-lucide-copy'"
          class="min-h-10 sm:min-h-0"
          @click="copyJson"
        >
          {{ copied ? '已复制' : '复制' }}
        </UButton>
      </div>
    </div>

    <!-- JSON 代码展示框 -->
    <pre class="max-h-60 overflow-x-auto rounded-md bg-muted p-4 font-mono text-xs leading-relaxed">{{ jsonText }}</pre>

    <!-- 导入 JSON 模态窗 -->
    <UModal v-model:open="showImportModal" title="导入构建请求 JSON" description="粘贴完整的构建请求 JSON，将自动填充表单配置">
      <template #body>
        <div class="space-y-3">
          <UTextarea
            v-model="importText"
            placeholder="粘贴 JSON 请求体..."
            :rows="8"
            class="w-full font-mono text-xs"
          />
          <UAlert v-if="importError" color="error" :title="importError" />
        </div>
      </template>
      <template #footer>
        <div class="flex w-full items-center justify-end gap-2">
          <UButton color="neutral" variant="ghost" class="min-h-10" @click="showImportModal = false">取消</UButton>
          <UButton color="primary" class="min-h-10" @click="handleImport">确认导入</UButton>
        </div>
      </template>
    </UModal>
  </div>
</template>
