import type {
  RegistrySchema,
  RegistrySecretEdits,
  RegistryValuesState,
  StartupState
} from '~/utils/registry'
import { buildRegistryPayload, parseRegistryError, registryDirtyKeys } from '~/utils/registry'
import { cloneTree } from '~/utils/settings'

export function useRegistrySettings() {
  const api = useAdminApi()
  const schema = ref<RegistrySchema | null>(null)
  const state = ref<RegistryValuesState | null>(null)
  const startup = ref<StartupState | null>(null)
  const startupError = ref<string | null>(null)
  const draft = ref<Record<string, unknown>>({})
  const secretEdits = ref<RegistrySecretEdits>({})
  const loading = ref(false)
  const saving = ref(false)
  const error = ref<string | null>(null)
  const saveError = ref<string | null>(null)
  const savedMessage = ref('')
  const conflict = ref(false)

  const dirtyKeys = computed(() => state.value
    ? registryDirtyKeys(state.value.values ?? {}, draft.value, secretEdits.value)
    : [])
  const dirtySet = computed(() => new Set(dirtyKeys.value))
  const dirtyCount = computed(() => dirtyKeys.value.length)

  function applyState(next: RegistryValuesState) {
    state.value = next
    draft.value = cloneTree(next.values ?? {})
    secretEdits.value = {}
  }

  async function fetchSchema() {
    try {
      schema.value = await api<RegistrySchema>('/settings/registry/schema')
    } catch (e) {
      error.value = getApiErrorMessage(e, '无法加载配置注册表')
    }
  }

  async function fetchValues() {
    try {
      applyState(await api<RegistryValuesState>('/settings/registry/values'))
    } catch (e) {
      error.value = getApiErrorMessage(e, '无法加载配置值')
    }
  }

  async function fetchStartup() {
    startupError.value = null
    try {
      startup.value = await api<StartupState>('/settings/registry/startup')
    } catch (e) {
      startupError.value = getApiErrorMessage(e, '无法加载启动期配置')
    }
  }

  async function load() {
    loading.value = true
    error.value = null
    await Promise.all([fetchSchema(), fetchValues(), fetchStartup()])
    loading.value = false
  }

  function setValue(key: string, value: unknown) {
    const next = { ...draft.value }
    if (value === undefined) Reflect.deleteProperty(next, key)
    else next[key] = cloneTree(value)
    draft.value = next
    savedMessage.value = ''
  }

  // resetField 丢弃草稿（含 secret 编辑），保存时会作为 reset 回退到默认值。
  function resetField(key: string) {
    const next = { ...draft.value }
    Reflect.deleteProperty(next, key)
    draft.value = next
    const secrets = { ...secretEdits.value }
    Reflect.deleteProperty(secrets, key)
    secretEdits.value = secrets
    savedMessage.value = ''
  }

  function setSecret(key: string, value: string) {
    secretEdits.value = { ...secretEdits.value, [key]: { value, clear: false } }
    savedMessage.value = ''
  }

  function clearSecret(key: string) {
    secretEdits.value = { ...secretEdits.value, [key]: { value: '', clear: true } }
    savedMessage.value = ''
  }

  function undoSecret(key: string) {
    const next = { ...secretEdits.value }
    Reflect.deleteProperty(next, key)
    secretEdits.value = next
    savedMessage.value = ''
  }

  function discard() {
    if (!state.value) return
    draft.value = cloneTree(state.value.values ?? {})
    secretEdits.value = {}
    saveError.value = null
    savedMessage.value = ''
    conflict.value = false
  }

  async function save(): Promise<boolean> {
    if (!state.value) return false
    const payload = buildRegistryPayload(state.value.values ?? {}, draft.value, secretEdits.value)
    if (Object.keys(payload.values).length === 0 && payload.reset.length === 0) {
      discard()
      return true
    }
    saving.value = true
    saveError.value = null
    savedMessage.value = ''
    conflict.value = false
    try {
      const res = await api<RegistryValuesState>('/settings/registry/values', {
        method: 'PUT',
        body: { values: payload.values, reset: payload.reset, revision: state.value.revision }
      })
      applyState(res)
      savedMessage.value = '已保存'
      return true
    } catch (e) {
      const parsed = parseRegistryError(e)
      conflict.value = parsed.kind === 'conflict'
      if (parsed.state) applyState(parsed.state)
      else if (conflict.value) await fetchValues()
      saveError.value = conflict.value
        ? `${parsed.message}；已刷新为最新配置，请重新编辑`
        : parsed.message
      return false
    } finally {
      saving.value = false
    }
  }

  return {
    schema,
    state,
    startup,
    startupError,
    draft,
    secretEdits,
    loading,
    saving,
    error,
    saveError,
    savedMessage,
    conflict,
    dirtyKeys,
    dirtySet,
    dirtyCount,
    load,
    fetchSchema,
    fetchValues,
    fetchStartup,
    setValue,
    resetField,
    setSecret,
    clearSecret,
    undoSecret,
    discard,
    save
  }
}
