export default defineNuxtRouteMiddleware(async (to) => {
  if (to.path === '/login' || to.path === '/setup') return
  try {
    const authConfig = await useAdminApi()<{ setup_required?: boolean }>('/auth/config', { redirectOnUnauthorized: false })
    if (authConfig?.setup_required) return navigateTo('/setup', { replace: true })
    await useAdminApi()('/me', { redirectOnUnauthorized: false })
  } catch (error) {
    if (getHttpStatus(error) === 401) return navigateTo('/login', { replace: true })
    return abortNavigation(createError({ statusCode: 503, statusMessage: '无法连接管理服务，请稍后重试' }))
  }
})
