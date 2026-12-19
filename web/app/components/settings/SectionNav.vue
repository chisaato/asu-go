<script setup lang="ts">
interface NavItem {
  id: string
  label: string
  icon?: string
}

const props = defineProps<{ items: NavItem[] }>()

const active = ref(props.items[0]?.id ?? '')
let observer: IntersectionObserver | null = null

function setupObserver() {
  observer?.disconnect()
  if (typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver((entries) => {
    const visible = entries
      .filter(entry => entry.isIntersecting)
      .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
    if (visible[0]) active.value = visible[0].target.id
  }, { rootMargin: '-15% 0px -70% 0px' })
  for (const item of props.items) {
    const element = document.getElementById(item.id)
    if (element) observer.observe(element)
  }
}

onMounted(() => nextTick(setupObserver))
watch(() => props.items.map(item => item.id).join(','), () => nextTick(setupObserver))
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div class="sticky top-0 z-20 -mx-4 mb-6 border-b border-default bg-background/95 px-4 py-3 backdrop-blur lg:sticky lg:top-6 lg:mx-0 lg:mb-0 lg:border-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none">
    <!-- 手机：横向 chips -->
    <nav class="flex gap-2 overflow-x-auto pb-1 lg:hidden" aria-label="设置分区导航">
      <a
        v-for="item in items"
        :key="item.id"
        :href="`#${item.id}`"
        class="inline-flex h-11 shrink-0 items-center gap-2 rounded-full border px-3 text-xs font-medium"
        :class="active === item.id ? 'border-default bg-muted text-highlighted' : 'border-default text-muted'"
      >
        <UIcon v-if="item.icon" :name="item.icon" class="size-3.5" />
        {{ item.label }}
      </a>
    </nav>

    <!-- 桌面：侧边目录 -->
    <nav class="hidden flex-col gap-1 lg:flex" aria-label="设置分区导航">
      <p class="mb-2 px-3 text-xs font-semibold uppercase tracking-wide text-muted">配置分区</p>
      <a
        v-for="item in items"
        :key="item.id"
        :href="`#${item.id}`"
        class="flex items-center gap-2 rounded-lg px-3 py-2 text-sm"
        :class="active === item.id ? 'bg-muted font-medium text-highlighted' : 'text-muted'"
      >
        <UIcon v-if="item.icon" :name="item.icon" class="size-4 shrink-0" />
        <span class="truncate">{{ item.label }}</span>
      </a>
    </nav>
  </div>
</template>
