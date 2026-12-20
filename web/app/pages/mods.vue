<script setup lang="ts">
import { plainNumberFormat } from '~/utils/format'
import type { ModPreviewFormState } from '~/utils/mods'
import {
  createDefaultModPreviewForm,
  groupPreviewResults,
  MOD_DISTRO_OPTIONS,
  MOD_FILESYSTEM_OPTIONS,
  summarizeMatch
} from '~/utils/mods'

const {
  mods,
  loading,
  error,
  toggleError,
  preview,
  previewing,
  previewError,
  stalePreview,
  isToggling,
  fetchMods,
  toggleMod,
  runPreview
} = useMods()

const form = ref<ModPreviewFormState>(createDefaultModPreviewForm())
const expandedScripts = ref<Record<string, boolean>>({})

const disabledModOptions = computed(() => mods.value.map(mod => ({
  value: mod.id,
  label: mod.name,
  description: mod.id
})))

const grouped = computed(() => preview.value ? groupPreviewResults(preview.value) : null)

onMounted(() => {
  void fetchMods()
})

function isScriptExpanded(id: string): boolean {
  return Boolean(expandedScripts.value[id])
}

function toggleScript(id: string) {
  expandedScripts.value = {
    ...expandedScripts.value,
    [id]: !expandedScripts.value[id]
  }
}

function resetForm() {
  form.value = createDefaultModPreviewForm()
}

async function handleRunPreview() {
  expandedScripts.value = {}
  await runPreview(form.value)
}
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <!-- 页面头部 -->
    <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">构建修改 (Mods)</h1>
        <p class="mt-1 text-sm text-muted">
          管理编译进二进制的内置构建修改规则，查看适用条件与具体更改，并通过 Dry run 预览执行效果。
        </p>
      </div>
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-refresh-cw"
        :loading="loading"
        class="min-h-11 self-start sm:min-h-10 sm:self-auto"
        @click="fetchMods"
      >
        刷新
      </UButton>
    </header>

    <!-- 规则列表 -->
    <section class="rounded-xl border border-default bg-elevated">
      <header class="flex flex-wrap items-start justify-between gap-3 border-b border-muted p-4 sm:p-5">
        <div class="flex min-w-0 flex-1 items-start gap-3">
          <UIcon name="i-lucide-puzzle" class="mt-0.5 size-4 shrink-0 text-muted" />
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-sm font-semibold text-highlighted">规则列表</h2>
              <UBadge v-if="mods.length" color="neutral" variant="soft" size="sm" class="rounded-md bg-muted">
                {{ mods.length }} 条
              </UBadge>
            </div>
            <p class="mt-1 text-xs text-muted">
              开关切换立即保存并在下次构建时生效；请求方可在构建参数中按 ID 退出。
            </p>
          </div>
        </div>
      </header>

      <div
        v-if="toggleError"
        class="flex items-start justify-between gap-3 border-b border-muted bg-error/10 px-4 py-3 text-xs text-error sm:px-5"
        role="alert"
      >
        <div class="flex min-w-0 items-start gap-2">
          <UIcon name="i-lucide-circle-alert" class="mt-0.5 size-3.5 shrink-0" />
          <span class="min-w-0 break-words">{{ toggleError }}</span>
        </div>
        <button
          type="button"
          class="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-md text-error/80 hover:text-error"
          aria-label="关闭提示"
          @click="toggleError = null"
        >
          <UIcon name="i-lucide-x" class="size-3.5" />
        </button>
      </div>

      <div
        v-if="error && mods.length"
        class="border-b border-muted bg-error/10 px-4 py-3 text-xs text-error sm:px-5"
        role="alert"
      >
        {{ error }}
      </div>

      <div v-if="loading && !mods.length" class="flex items-center gap-2 px-4 py-5 text-sm text-muted sm:px-5">
        <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" />
        正在加载构建修改规则…
      </div>

      <div v-else-if="error && !mods.length" class="flex flex-col items-start gap-3 px-4 py-5 sm:flex-row sm:items-center sm:justify-between sm:px-5">
        <p class="text-xs text-error">{{ error }}</p>
        <UButton
          color="neutral"
          variant="soft"
          size="sm"
          icon="i-lucide-refresh-cw"
          class="min-h-11 sm:min-h-9"
          @click="fetchMods"
        >
          重试
        </UButton>
      </div>

      <EmptyState
        v-else-if="!mods.length"
        title="暂无内置构建修改"
        description="当前服务端未注册任何构建修改 (Mod)。"
        icon="i-lucide-puzzle"
      />

      <ul v-else class="divide-y divide-muted">
        <li
          v-for="mod in mods"
          :key="mod.id"
          class="space-y-3 p-4 sm:p-5"
        >
          <div class="flex items-start justify-between gap-4 sm:items-center">
            <div class="min-w-0 flex-1 space-y-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-sm font-semibold text-highlighted">{{ mod.name }}</span>
                <UBadge
                  :color="mod.enabled ? 'success' : 'neutral'"
                  variant="soft"
                  size="sm"
                  class="rounded-md"
                  :class="mod.enabled ? '' : 'bg-muted'"
                >
                  {{ mod.enabled ? '已启用' : '已禁用' }}
                </UBadge>
                <span class="font-mono text-xs text-dimmed">{{ mod.id }}</span>
                <span v-if="isToggling(mod.id)" class="inline-flex items-center gap-1 text-xs text-muted">
                  <UIcon name="i-lucide-loader-circle" class="size-3.5 animate-spin" />
                  保存中…
                </span>
              </div>
              <p class="text-xs text-muted">{{ mod.description }}</p>
            </div>

            <div class="flex min-h-11 shrink-0 items-center">
              <USwitch
                :aria-label="`${mod.enabled ? '禁用' : '启用'} ${mod.name}`"
                :model-value="mod.enabled"
                :disabled="isToggling(mod.id)"
                size="lg"
                @update:model-value="value => toggleMod(mod.id, Boolean(value))"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 lg:grid-cols-2">
            <!-- 适用条件 -->
            <div class="space-y-2 rounded-lg bg-muted p-3">
              <p class="text-xs font-medium text-muted">适用条件</p>
              <div v-if="summarizeMatch(mod.when).always" class="flex flex-wrap items-center gap-1.5">
                <UBadge color="neutral" variant="soft" size="sm" class="rounded-md bg-default">
                  总是应用
                </UBadge>
              </div>
              <div v-else class="flex flex-wrap gap-1.5">
                <span
                  v-for="dim in summarizeMatch(mod.when).dimensions"
                  :key="`${mod.id}-when-${dim.key}`"
                  class="inline-flex max-w-full flex-wrap items-center gap-1 rounded-md bg-default px-2 py-1 text-xs"
                >
                  <span class="text-muted">{{ dim.label }}：</span>
                  <span class="break-all font-mono text-highlighted">{{ dim.values.join('、') }}</span>
                </span>
              </div>
            </div>

            <!-- 具体更改 -->
            <div class="space-y-2 rounded-lg bg-muted p-3">
              <p class="text-xs font-medium text-muted">具体更改</p>
              <ul v-if="mod.changes.length" class="space-y-1.5 text-xs text-default">
                <li
                  v-for="(change, index) in mod.changes"
                  :key="`${mod.id}-change-${index}`"
                  class="flex items-start gap-2"
                >
                  <span class="mt-1.5 size-1.5 shrink-0 rounded-full bg-dimmed" />
                  <span class="min-w-0 break-words leading-relaxed">{{ change }}</span>
                </li>
              </ul>
              <p v-else class="text-xs text-dimmed">暂无具体更改说明。</p>
            </div>
          </div>
        </li>
      </ul>
    </section>

    <!-- Dry run 表单与结果 -->
    <section class="rounded-xl border border-default bg-elevated">
      <header class="flex items-start gap-3 border-b border-muted p-4 sm:p-5">
        <UIcon name="i-lucide-flask-conical" class="mt-0.5 size-4 shrink-0 text-muted" />
        <div class="min-w-0">
          <h2 class="text-sm font-semibold text-highlighted">Dry run 模拟评估</h2>
          <p class="mt-1 text-xs text-muted">
            输入假设的构建请求参数，预览会被应用或跳过的 Mod 及最终产生的镜像与配置修改，不会触发真实构建。
          </p>
        </div>
      </header>

      <form class="space-y-5 p-4 sm:p-5" @submit.prevent="handleRunPreview">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <UFormField label="发行版 (distro)">
            <USelect
              id="mods-preview-distro"
              v-model="form.distro"
              :items="[...MOD_DISTRO_OPTIONS]"
              value-key="value"
              size="lg"
              class="h-11 w-full sm:h-10"
            />
          </UFormField>

          <UFormField label="版本 (version)">
            <UInput
              id="mods-preview-version"
              v-model="form.version"
              placeholder="例如 24.10.6"
              class="h-11 w-full font-mono sm:h-10"
              autocomplete="off"
            />
          </UFormField>

          <UFormField label="目标平台 (target)">
            <UInput
              id="mods-preview-target"
              v-model="form.target"
              placeholder="例如 x86/64"
              class="h-11 w-full font-mono sm:h-10"
              autocomplete="off"
            />
          </UFormField>

          <UFormField label="设备 Profile (profile)">
            <UInput
              id="mods-preview-profile"
              v-model="form.profile"
              placeholder="例如 generic"
              class="h-11 w-full font-mono sm:h-10"
              autocomplete="off"
            />
          </UFormField>
        </div>

        <UFormField label="软件包 (packages)" hint="回车或失焦添加标签，可留空">
          <UInputTags
            id="mods-preview-packages"
            :model-value="form.packages"
            :add-on-blur="true"
            :ui="{ item: 'ring-0 bg-muted rounded-md font-mono text-xs' }"
            placeholder="输入软件包名后回车添加"
            class="min-h-11 w-full sm:min-h-10"
            @update:model-value="value => form.packages = value.map(String)"
          />
        </UFormField>

        <div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
          <UFormField label="文件系统 (filesystem)">
            <USelect
              id="mods-preview-filesystem"
              v-model="form.filesystem"
              :items="[...MOD_FILESYSTEM_OPTIONS]"
              size="lg"
              class="h-11 w-full sm:h-10"
            />
          </UFormField>

          <UFormField label="内核分区大小 (kernel_size_mb)">
            <div class="flex items-center gap-2">
              <UInputNumber
                id="mods-preview-kernel-size"
                v-model="form.kernel_size_mb"
                :min="0"
                :step="1"
                :format-options="plainNumberFormat"
                :increment="false"
                :decrement="false"
                placeholder="0 表示不限制"
                class="h-11 w-full font-mono tabular-nums sm:h-10"
              />
              <span class="shrink-0 text-xs text-muted">MB</span>
            </div>
          </UFormField>

          <UFormField label="请求方退出 (mods_disabled)" hint="可留空">
            <div class="space-y-1.5">
              <USelect
                v-if="disabledModOptions.length"
                id="mods-preview-disabled"
                v-model="form.mods_disabled"
                :items="disabledModOptions"
                value-key="value"
                multiple
                placeholder="留空表示不退出"
                size="lg"
                class="min-h-11 w-full sm:min-h-10"
              />
              <UInputTags
                v-else
                id="mods-preview-disabled"
                :model-value="form.mods_disabled"
                :add-on-blur="true"
                :ui="{ item: 'ring-0 bg-muted rounded-md font-mono text-xs' }"
                placeholder="输入 Mod ID 后回车添加"
                class="min-h-11 w-full sm:min-h-10"
                @update:model-value="value => form.mods_disabled = value.map(String)"
              />
              <div v-if="form.mods_disabled.length" class="flex items-center justify-between gap-2 text-xs text-muted">
                <span class="truncate font-mono">已选：{{ form.mods_disabled.join(', ') }}</span>
                <button
                  type="button"
                  class="shrink-0 cursor-pointer text-default underline-offset-2 hover:text-highlighted hover:underline"
                  @click="form.mods_disabled = []"
                >
                  清空
                </button>
              </div>
            </div>
          </UFormField>
        </div>

        <div class="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-end">
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            icon="i-lucide-rotate-ccw"
            :disabled="previewing"
            class="min-h-11 justify-center sm:min-h-10"
            @click="resetForm"
          >
            重置示例参数
          </UButton>
          <UButton
            type="submit"
            color="primary"
            icon="i-lucide-play"
            :loading="previewing"
            class="min-h-11 justify-center sm:min-h-10"
          >
            运行 Dry run
          </UButton>
        </div>
      </form>

      <!-- 结果区 -->
      <div class="space-y-6 border-t border-muted p-4 sm:p-5">
        <div
          v-if="previewError"
          class="flex items-start gap-2 rounded-lg bg-error/10 px-3 py-2.5 text-xs text-error"
          role="alert"
        >
          <UIcon name="i-lucide-circle-alert" class="mt-0.5 size-3.5 shrink-0" />
          <span>{{ previewError }}</span>
        </div>

        <div
          v-if="stalePreview && grouped"
          class="flex items-start gap-2 rounded-lg bg-warning/10 px-3 py-2.5 text-xs text-warning"
        >
          <UIcon name="i-lucide-info" class="mt-0.5 size-3.5 shrink-0" />
          <span>Mod 启用状态已变更，以下结果基于变更前状态；再次点击「运行 Dry run」即可刷新。</span>
        </div>

        <div v-if="previewing && !grouped" class="flex items-center gap-2 py-2 text-sm text-muted">
          <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" />
          正在模拟评估…
        </div>

        <p v-else-if="!grouped && !previewError" class="text-xs text-muted">
          填写上方参数并点击「运行 Dry run」，即可查看各 Mod 的应用与跳过明细及汇总效果。
        </p>

        <template v-else-if="grouped">
          <!-- 结果概览 -->
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-highlighted">模拟结果</h3>
            <div class="flex flex-wrap items-center gap-2">
              <UBadge color="success" variant="soft" size="sm" class="rounded-md">
                已应用 {{ grouped.appliedCount }}
              </UBadge>
              <UBadge color="neutral" variant="soft" size="sm" class="rounded-md bg-muted">
                未应用 {{ grouped.skippedCount }}
              </UBadge>
              <UBadge color="neutral" variant="soft" size="sm" class="rounded-md bg-muted">
                镜像规则 {{ grouped.mirrorCount }}
              </UBadge>
              <UBadge color="neutral" variant="soft" size="sm" class="rounded-md bg-muted">
                .config {{ grouped.configCount }}
              </UBadge>
            </div>
          </div>

          <!-- 已应用 -->
          <div class="space-y-3">
            <h4 class="text-xs font-semibold text-muted">已应用 ({{ grouped.appliedCount }})</h4>
            <p v-if="!grouped.applied.length" class="rounded-lg bg-muted px-3.5 py-3 text-xs text-muted">
              本次模拟没有命中并应用的 Mod。
            </p>
            <div v-else class="space-y-3">
              <article
                v-for="item in grouped.applied"
                :key="item.id"
                class="space-y-3 rounded-lg bg-muted p-3.5 sm:p-4"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <span class="text-sm font-medium text-highlighted">{{ item.name }}</span>
                    <span class="font-mono text-xs text-dimmed">{{ item.id }}</span>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <UBadge color="success" variant="soft" size="sm" class="rounded-md">
                      已应用
                    </UBadge>
                    <UBadge v-if="item.counts.mirrors" color="neutral" variant="soft" size="sm" class="rounded-md bg-default">
                      镜像 {{ item.counts.mirrors }}
                    </UBadge>
                    <UBadge v-if="item.counts.config" color="neutral" variant="soft" size="sm" class="rounded-md bg-default">
                      .config {{ item.counts.config }}
                    </UBadge>
                    <UBadge v-if="item.counts.script" color="neutral" variant="soft" size="sm" class="rounded-md bg-default">
                      脚本 {{ item.counts.script }}
                    </UBadge>
                  </div>
                </div>

                <p v-if="!item.hasEffects" class="text-xs text-muted">
                  本次命中，但当前条件下未产生具体修改。
                </p>

                <div v-if="item.effects.mirrors.length" class="space-y-1.5">
                  <p class="text-xs font-medium text-muted">镜像规则</p>
                  <ul class="space-y-1.5">
                    <li
                      v-for="(mirror, index) in item.effects.mirrors"
                      :key="`${item.id}-mirror-${index}`"
                      class="rounded-lg bg-default px-3 py-2 font-mono text-xs"
                    >
                      <div class="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-2">
                        <span class="break-all text-muted">{{ mirror.from }}</span>
                        <UIcon name="i-lucide-arrow-right" class="hidden size-3.5 shrink-0 text-dimmed sm:inline" />
                        <span class="break-all text-highlighted">{{ mirror.to }}</span>
                      </div>
                    </li>
                  </ul>
                </div>

                <div v-if="item.effects.config.length" class="space-y-1.5">
                  <p class="text-xs font-medium text-muted">.config 修改</p>
                  <ul class="space-y-1.5">
                    <li
                      v-for="(cfg, index) in item.effects.config"
                      :key="`${item.id}-cfg-${index}`"
                      class="break-all rounded-lg bg-default px-3 py-2 font-mono text-xs"
                    >
                      <span class="text-highlighted">{{ cfg.key }}</span><span class="text-dimmed">=</span><span class="text-default">{{ cfg.value }}</span>
                    </li>
                  </ul>
                </div>

                <div v-if="item.effects.script.length" class="space-y-2">
                  <button
                    type="button"
                    class="flex min-h-11 w-full cursor-pointer items-center justify-between gap-2 rounded-lg bg-default px-3 py-2 text-left text-xs font-medium text-default transition-colors hover:text-highlighted sm:min-h-9"
                    :aria-expanded="isScriptExpanded(item.id)"
                    @click="toggleScript(item.id)"
                  >
                    <span>脚本片段（{{ item.effects.script.length }} 行）</span>
                    <UIcon
                      :name="isScriptExpanded(item.id) ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
                      class="size-4 shrink-0 text-muted"
                    />
                  </button>
                  <pre
                    v-if="isScriptExpanded(item.id)"
                    class="overflow-x-auto rounded-lg bg-default p-3 font-mono text-xs leading-relaxed text-default"
                  ><code>{{ item.effects.script.join('\n') }}</code></pre>
                </div>
              </article>
            </div>
          </div>

          <!-- 未应用 -->
          <div class="space-y-3">
            <h4 class="text-xs font-semibold text-muted">未应用 ({{ grouped.skippedCount }})</h4>
            <p v-if="!grouped.skipped.length" class="rounded-lg bg-muted px-3.5 py-3 text-xs text-muted">
              所有已注册 Mod 均已应用。
            </p>
            <ul v-else class="space-y-2">
              <li
                v-for="item in grouped.skipped"
                :key="item.id"
                class="flex flex-col gap-2 rounded-lg bg-muted p-3.5 sm:flex-row sm:items-center sm:justify-between"
              >
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                  <span class="text-sm font-medium text-highlighted">{{ item.name }}</span>
                  <span class="font-mono text-xs text-dimmed">{{ item.id }}</span>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                  <UBadge
                    :color="item.reasonMeta.color"
                    variant="soft"
                    size="sm"
                    class="rounded-md"
                    :class="item.reasonMeta.color === 'neutral' ? 'bg-default' : ''"
                  >
                    {{ item.reasonMeta.label }}
                  </UBadge>
                  <span class="text-xs text-muted">{{ item.reason }}</span>
                </div>
              </li>
            </ul>
          </div>

          <!-- 汇总效果 -->
          <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div class="space-y-2.5">
              <div class="flex items-center justify-between gap-2">
                <h4 class="text-xs font-semibold text-muted">汇总镜像规则</h4>
                <span class="font-mono text-[11px] text-dimmed">{{ grouped.mirrorCount }} 条</span>
              </div>
              <div class="rounded-lg bg-muted p-3.5">
                <p v-if="!grouped.mirrors.length" class="text-xs text-muted">
                  本次模拟没有生效的镜像规则。
                </p>
                <ol v-else class="space-y-2">
                  <li
                    v-for="(mirror, index) in grouped.mirrors"
                    :key="`sum-mirror-${index}`"
                    class="rounded-lg bg-default px-3 py-2 font-mono text-xs"
                  >
                    <div class="flex items-start gap-2">
                      <span class="shrink-0 text-dimmed">{{ index + 1 }}.</span>
                      <div class="min-w-0 flex-1 space-y-1">
                        <p class="break-all text-muted">{{ mirror.from }}</p>
                        <p class="break-all text-highlighted">→ {{ mirror.to }}</p>
                      </div>
                    </div>
                  </li>
                </ol>
              </div>
            </div>

            <div class="space-y-2.5">
              <div class="flex items-center justify-between gap-2">
                <h4 class="text-xs font-semibold text-muted">汇总 .config 修改</h4>
                <span class="font-mono text-[11px] text-dimmed">{{ grouped.configCount }} 项</span>
              </div>
              <div class="rounded-lg bg-muted p-3.5">
                <p v-if="!grouped.config.length" class="text-xs text-muted">
                  本次模拟没有生效的 .config 修改。
                </p>
                <ul v-else class="space-y-1.5">
                  <li
                    v-for="(cfg, index) in grouped.config"
                    :key="`sum-cfg-${index}`"
                    class="break-all rounded-lg bg-default px-3 py-2 font-mono text-xs"
                  >
                    <span class="text-highlighted">{{ cfg.key }}</span><span class="text-dimmed">=</span><span class="text-default">{{ cfg.value }}</span>
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </template>
      </div>
    </section>
  </div>
</template>
