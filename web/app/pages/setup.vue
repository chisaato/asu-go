<script setup lang="ts">
definePageMeta({ layout: 'auth' })

const api = useAdminApi()
const name = ref('')
const password = ref('')
const confirm = ref('')
const busy = ref(false)
const error = ref('')

async function submit() {
  error.value = ''
  if (password.value !== confirm.value) {
    error.value = '两次输入的密码不一致'
    return
  }
  if (password.value.length < 8) {
    error.value = '密码至少 8 位'
    return
  }
  busy.value = true
  try {
    await api('/auth/setup', {
      method: 'POST',
      body: { name: name.value, password: password.value },
      redirectOnUnauthorized: false
    })
    await navigateTo('/login', { replace: true })
  } catch (cause) {
    error.value = getApiErrorMessage(cause, '创建管理员失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="w-full max-w-sm">
    <UCard class="w-full">
      <template #header>
        <div class="flex items-center gap-3">
          <div class="flex size-9 items-center justify-center rounded-lg bg-primary text-base font-semibold text-white">
            A
          </div>
          <div>
            <h1 class="text-lg font-semibold text-highlighted">初始化管理账号</h1>
            <p class="mt-0.5 text-xs text-muted">首次启动引导 · 创建唯一管理员</p>
          </div>
        </div>
      </template>

      <form class="space-y-4" @submit.prevent="submit">
        <UFormField label="用户名" name="name" required>
          <UInput v-model="name" autocomplete="username" placeholder="admin" class="h-10 w-full" />
        </UFormField>
        <UFormField label="密码" name="password" required>
          <UInput v-model="password" type="password" autocomplete="new-password" placeholder="至少 8 位" class="h-10 w-full" />
        </UFormField>
        <UFormField label="确认密码" name="confirm" required>
          <UInput v-model="confirm" type="password" autocomplete="new-password" class="h-10 w-full" />
        </UFormField>

        <UAlert v-if="error" color="error" variant="soft" :description="error" />

        <UButton type="submit" color="primary" block class="min-h-10" :loading="busy">创建管理员并继续</UButton>
      </form>
    </UCard>
  </main>
</template>
