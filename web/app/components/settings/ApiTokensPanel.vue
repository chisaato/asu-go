<script setup lang="ts">
import type { ApiToken, CreatedApiToken } from '~/utils/tokens'
import { formatTokenTime, localToRFC3339, tokenState } from '~/utils/tokens'

const { tokens, loading, creating, revoking, error, createError, fetchTokens, createToken, revokeToken } = useApiTokens()

const createOpen = ref(false)
const revealOpen = ref(false)
const revokeOpen = ref(false)
const name = ref('')
const expiresLocal = ref('')
const created = ref<CreatedApiToken | null>(null)
const copied = ref(false)
const pendingRevoke = ref<ApiToken | null>(null)

onMounted(() => {
  void fetchTokens()
})

function openCreate() {
  name.value = ''
  expiresLocal.value = ''
  createError.value = null
  createOpen.value = true
}

async function submitCreate() {
  const trimmed = name.value.trim()
  if (!trimmed) return
  let expiresAt: string | null = null
  if (expiresLocal.value) {
    expiresAt = localToRFC3339(expiresLocal.value)
    if (!expiresAt || Date.parse(expiresAt) <= Date.now()) {
      createError.value = '过期时间必须晚于当前时间'
      return
    }
  }
  try {
    created.value = await createToken(trimmed, expiresAt)
    copied.value = false
    createOpen.value = false
    revealOpen.value = true
  } catch {
    /* createError 已由 composable 填充 */
  }
}

async function copyToken() {
  const text = created.value?.token
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
  } catch {
    copied.value = false
  }
}

function selectToken(event: Event) {
  (event.target as HTMLInputElement | null)?.select()
}

function askRevoke(token: ApiToken) {
  pendingRevoke.value = token
  revokeOpen.value = true
}

async function confirmRevoke() {
  if (!pendingRevoke.value) return
  const ok = await revokeToken(pendingRevoke.value.id)
  if (ok) {
    revokeOpen.value = false
    pendingRevoke.value = null
  }
}

function stateBadge(token: ApiToken) {
  const state = tokenState(token)
  if (state === 'revoked') return { label: '已撤销', color: 'error' as const }
  if (state === 'expired') return { label: '已过期', color: 'warning' as const }
  return { label: '有效', color: 'success' as const }
}
</script>

<template>
  <section id="api-tokens" class="scroll-mt-24 rounded-xl border border-default bg-elevated/50">
    <header class="flex flex-wrap items-start justify-between gap-3 border-b border-default p-4 sm:p-5">
      <div class="flex min-w-0 items-start gap-3">
        <div class="rounded-md bg-muted p-2 text-muted">
          <UIcon name="i-lucide-key-round" class="size-4" />
        </div>
        <div class="min-w-0">
          <h2 class="text-sm font-semibold text-highlighted">API Token</h2>
          <p class="mt-1 text-xs text-muted">
            供脚本与 CLI 以 <span class="font-mono">Authorization: Bearer asu_…</span> 访问管理 API；明文只在创建时显示一次。
          </p>
        </div>
      </div>
      <UButton icon="i-lucide-plus" class="min-h-11 shrink-0 sm:min-h-9" @click="openCreate">
        创建 Token
      </UButton>
    </header>

    <div v-if="loading && !tokens.length" class="flex items-center gap-2 px-4 py-5 text-sm text-muted sm:px-5">
      <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" />
      正在读取 Token…
    </div>

    <div v-else-if="error" class="flex flex-col items-start gap-3 px-4 py-5 sm:flex-row sm:items-center sm:justify-between sm:px-5">
      <p class="text-xs text-error">{{ error }}</p>
      <UButton color="neutral" variant="outline" size="sm" icon="i-lucide-refresh-cw" class="min-h-11 sm:min-h-9" @click="fetchTokens">
        重试
      </UButton>
    </div>

    <EmptyState
      v-else-if="!tokens.length"
      title="还没有 API Token"
      description="创建一个 Token 供 CI、脚本或命令行工具使用。"
      icon="i-lucide-key-round"
    />

    <ul v-else class="divide-y divide-default">
      <li
        v-for="token in tokens"
        :key="token.id"
        class="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:p-5"
      >
        <div class="min-w-0 space-y-1.5">
          <div class="flex flex-wrap items-center gap-2">
            <p class="truncate text-sm font-medium text-highlighted">{{ token.name }}</p>
            <UBadge :color="stateBadge(token).color" variant="subtle" size="sm" class="rounded-md">
              {{ stateBadge(token).label }}
            </UBadge>
          </div>
          <p class="font-mono text-xs text-muted">{{ token.prefix }}…</p>
          <dl class="flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-muted">
            <div class="flex gap-1">
              <dt>创建</dt>
              <dd class="font-mono text-default">{{ formatTokenTime(token.created_at) }}</dd>
            </div>
            <div class="flex gap-1">
              <dt>最后使用</dt>
              <dd class="font-mono text-default">{{ token.last_used_at ? formatTokenTime(token.last_used_at) : '从未' }}</dd>
            </div>
            <div class="flex gap-1">
              <dt>过期</dt>
              <dd class="font-mono text-default">{{ token.expires_at ? formatTokenTime(token.expires_at) : '永不过期' }}</dd>
            </div>
            <div v-if="token.revoked_at" class="flex gap-1">
              <dt>撤销于</dt>
              <dd class="font-mono text-default">{{ formatTokenTime(token.revoked_at) }}</dd>
            </div>
          </dl>
        </div>
        <UButton
          v-if="!token.revoked_at"
          color="error"
          variant="soft"
          size="sm"
          icon="i-lucide-ban"
          class="min-h-11 shrink-0 sm:min-h-9"
          :loading="revoking === token.id"
          @click="askRevoke(token)"
        >
          撤销
        </UButton>
      </li>
    </ul>

    <!-- 创建 -->
    <UModal v-model:open="createOpen" title="创建 API Token" description="名称用于区分用途；过期时间可选。">
      <template #body>
        <div class="space-y-4">
          <UFormField label="名称" required>
            <UInput
              v-model="name"
              placeholder="例如：CI 部署脚本"
              class="h-11 w-full"
              maxlength="64"
              autocomplete="off"
              @keydown.enter.prevent="submitCreate"
            />
          </UFormField>
          <UFormField label="过期时间" hint="可选，留空表示永不过期">
            <UInput v-model="expiresLocal" type="datetime-local" class="h-11 w-full" />
          </UFormField>
          <p v-if="createError" class="text-xs text-error">{{ createError }}</p>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="ghost" class="min-h-11" :disabled="creating" @click="createOpen = false">
            取消
          </UButton>
          <UButton icon="i-lucide-key-round" class="min-h-11" :loading="creating" :disabled="!name.trim()" @click="submitCreate">
            创建
          </UButton>
        </div>
      </template>
    </UModal>

    <!-- 明文仅显示一次 -->
    <UModal v-model:open="revealOpen" title="Token 已创建" description="请立即复制保存，关闭后将无法再次查看明文。">
      <template #body>
        <div class="space-y-3">
          <div class="flex items-start gap-3 rounded-lg border border-warning/30 bg-warning/10 p-3">
            <UIcon name="i-lucide-triangle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
            <p class="text-xs text-muted">这是唯一一次显示明文的机会，请保存到密码管理器或 CI Secret 中。</p>
          </div>
          <div class="flex flex-col gap-2 sm:flex-row">
            <UInput
              :model-value="created?.token ?? ''"
              readonly
              class="h-11 w-full font-mono text-xs"
              @click="selectToken"
            />
            <UButton
              :icon="copied ? 'i-lucide-check' : 'i-lucide-copy'"
              color="neutral"
              variant="outline"
              class="min-h-11 shrink-0"
              @click="copyToken"
            >
              {{ copied ? '已复制' : '复制' }}
            </UButton>
          </div>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end">
          <UButton class="min-h-11" @click="revealOpen = false">我已保存</UButton>
        </div>
      </template>
    </UModal>

    <!-- 撤销二次确认 -->
    <ConfirmDialog
      v-model:open="revokeOpen"
      title="撤销 API Token"
      :description="pendingRevoke ? `撤销「${pendingRevoke.name}」后，使用该 Token 的脚本与工具将立即失去访问权限。` : ''"
      confirm-text="确认撤销"
      :loading="Boolean(pendingRevoke && revoking === pendingRevoke.id)"
      @confirm="confirmRevoke"
    />
  </section>
</template>
