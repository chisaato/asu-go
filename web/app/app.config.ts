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
    }
  }
})
