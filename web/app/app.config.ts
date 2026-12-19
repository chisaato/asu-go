export default defineAppConfig({
  ui: {
    colors: {
      primary: 'emerald',
      neutral: 'zinc'
    },
    card: {
      slots: {
        root: 'rounded-xl border border-default bg-elevated',
        body: 'p-4 sm:p-5'
      }
    },
    // 圆角三档：输入控件与按钮 8px、徽章 6px、卡片 12px。
    input: { slots: { base: 'rounded-lg' } },
    select: { slots: { base: 'rounded-lg' } },
    inputNumber: { slots: { base: 'rounded-lg' } },
    inputTags: { slots: { base: 'rounded-lg' } },
    button: { slots: { base: 'rounded-lg' } }
  }
})
