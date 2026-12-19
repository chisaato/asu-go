<script setup lang="ts">
interface NavItem {
  id: string
  label: string
  icon?: string
}

const props = defineProps<{ items: NavItem[] }>()

const active = ref(props.items[0]?.id ?? '')
let observer: IntersectionObserver | null = null

// 跟踪当前滚动到的分区；id 由各分区 section 提供。
function setupObserver() {
  observer?.disconnect()
  if (!props.items.some(item => item.id === active.value)) active.value = props.items[0]?.id ?? ''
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

function go(id: string) {
  active.value = id
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

onMounted(() => nextTick(setupObserver))
watch(() => props.items.map(item => item.id).join(','), () => nextTick(setupObserver))
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <!-- 外层在手机上是 contents（让 sticky 相对页面），桌面上是撑满高度的网格列 -->
  <div class="contents lg:block">
    <div class="sticky top-0 z-20 -mx-4 mb-6 border-b border-default bg-background/95 px-4 py-3 backdrop-blur lg:top-6 lg:mx-0 lg:mb-0 lg:border-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none">
      <!-- 手机：顶部下拉 -->
      <div class="lg:hidden">
        <label for="registry-section-select" class="sr-only">跳转到设置分区</label>
        <USelect
          id="registry-section-select"
          :model-value="active"
          :items="items.map(item => ({ value: item.id, label: item.label }))"
          size="lg"
          class="h-11 w-full"
          @update:model-value="value => go(String(value))"
        />
      </div>

      <!-- 桌面：侧边目录 -->
      <nav class="hidden flex-col gap-1 lg:flex" aria-label="设置分区导航">
        <p class="mb-2 px-3 text-xs font-semibold uppercase tracking-wide text-muted">配置分区</p>
        <a
          v-for="item in items"
          :key="item.id"
          :href="`#${item.id}`"
          class="flex min-h-10 items-center gap-2 rounded-lg px-3 py-2 text-sm transition-colors"
          :class="active === item.id ? 'bg-muted font-medium text-highlighted' : 'text-muted hover:bg-muted/60 hover:text-default'"
          :aria-current="active === item.id ? 'true' : undefined"
          @click.prevent="go(item.id)"
        >
          <UIcon v-if="item.icon" :name="item.icon" class="size-4 shrink-0" />
          <span class="truncate">{{ item.label }}</span>
        </a>
      </nav>
    </div>
  </div>
</template>
