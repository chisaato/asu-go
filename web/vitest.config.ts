import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  // 让测试能按 Nuxt 的 `~` 别名导入 app/ 下的 composables 与 utils
  resolve: {
    alias: {
      '~': fileURLToPath(new URL('./app', import.meta.url))
    }
  },
  test: { environment: 'node', include: ['tests/**/*.test.ts'] }
})
