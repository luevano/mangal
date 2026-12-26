import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { ApiError, errorMessage } from '@/api/errors'
import type { Me, Status } from '@/api/schemas'
import opScopes from '@/api/scopes.json'
import { useEvents } from './events'
import { timeZone } from '@/composables/format'

export type Scope =
  'read' | 'progress' | 'zip' | 'browse' | 'online' | 'download' | 'manage' | 'tokens' | 'admin'
// an API v1 operation, "METHOD /v1/path" as the spec has it (api/scopes.json)
export type Operation = keyof typeof opScopes

// the status of the server and who this browser is logged in as; asks to log in (the
// login dialog) when an action needs a login or a permission the user hasn't.
export const useStatus = defineStore('status', () => {
  const status = ref<Status>()
  const error = ref('')
  const loading = ref(false)
  // who the browser is, undefined until known (or when nobody is logged in)
  const me = ref<Me>()
  // every time shows in the user's zone
  watch(me, (m) => (timeZone.value = m?.timezone ?? ''))
  const checked = ref(false)
  // the login dialog: open, why, and who waits for it
  const loginAsked = ref(false)
  const loginReason = ref('')
  let waiting: ((ok: boolean) => void)[] = []
  const loginListeners: (() => void)[] = []

  const scopes = computed<string[]>(() => me.value?.scopes ?? [])
  // the library mangas' health errors and warnings (only for who may manage)
  const healthOf = computed(
    () => new Map((status.value?.health?.mangas ?? []).map((m) => [m.id, m]))
  )
  const online = computed(() => !!status.value && !error.value)
  const loggedIn = computed(() => !!me.value)

  // serve.auth none and the server's own mangal may do everything
  const everything = computed(() => me.value?.kind === 'none' || me.value?.kind === 'local')
  const admin = computed(() => everything.value || !!me.value?.admin)
  // serve.hide_unavailable off: every action shows, the server refuses what isn't allowed
  const hiding = computed(() => me.value?.hide_unavailable ?? true)

  // can is whether to show what needs the scope.
  function can(scope: Scope): boolean {
    return !hiding.value || everything.value || scopes.value.includes(scope)
  }

  // canAdmin is whether to show what needs the admin permission (users, settings, the log).
  function canAdmin(): boolean {
    return !hiding.value || admin.value
  }

  // allows is whether to show what calls the operation (its x-mangal-scope, or admin).
  function allows(op: Operation): boolean {
    const s: string = opScopes[op]
    if (s === 'public') return true
    if (s === 'admin') return canAdmin()
    return can(s as Scope)
  }

  async function refresh() {
    if (!me.value) return status.value
    loading.value = true
    try {
      status.value = await ok(client.GET('/v1/status'))
      error.value = ''
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        // the login ended (a new password, logged out elsewhere)
        me.value = undefined
      } else {
        error.value = errorMessage(e)
      }
    } finally {
      loading.value = false
    }
    return status.value
  }

  // the health badge follows what changes: the server counts again after the first refresh
  // and tells when the count is another
  let soon: ReturnType<typeof setTimeout> | undefined
  function refreshSoon() {
    clearTimeout(soon)
    soon = setTimeout(refresh, 500)
  }
  let listening = false
  function listen() {
    if (listening) return
    listening = true
    const events = useEvents()
    events.on('library', refreshSoon)
    events.on('watches', refreshSoon)
    events.on('health', (e) => {
      if (e.kind === 'summary') refreshSoon()
    })
  }

  // loadMe asks who the browser is; undefined when nobody is logged in.
  async function loadMe(): Promise<Me | undefined> {
    try {
      me.value = await ok(client.GET('/v1/auth/me'))
      error.value = ''
    } catch (e) {
      me.value = undefined
      if (!(e instanceof ApiError && e.status === 401)) error.value = errorMessage(e)
    }
    checked.value = true
    return me.value
  }

  // changed tells who follows the login (the app's session) that it's another one.
  function changed() {
    loginListeners.forEach((fn) => fn())
  }

  // login logs in; the ApiError says why not (401 wrong name or password, 429 too many).
  async function login(name: string, password: string, remember: boolean) {
    me.value = await ok(
      client.POST('/v1/auth/login', { body: { name: name.trim(), password, remember } })
    )
    checked.value = true
    await refresh()
    changed()
    settle(true)
  }

  async function logout() {
    try {
      await ok(client.POST('/v1/auth/logout'))
    } finally {
      me.value = undefined
      status.value = undefined
      changed()
    }
  }

  // askLogin opens the login dialog; true once logged in.
  function askLogin(reason: string): Promise<boolean> {
    loginReason.value = reason
    loginAsked.value = true
    return new Promise((resolve) => waiting.push(resolve))
  }

  function settle(done: boolean) {
    loginAsked.value = false
    const w = waiting
    waiting = []
    w.forEach((fn) => fn(done))
  }

  function cancelLogin() {
    settle(false)
  }

  function onLoginChange(fn: () => void) {
    loginListeners.push(fn)
  }

  return {
    status,
    error,
    loading,
    me,
    checked,
    loggedIn,
    loginAsked,
    loginReason,
    scopes,
    online,
    healthOf,
    admin,
    can,
    canAdmin,
    allows,
    refresh,
    listen,
    loadMe,
    changed,
    login,
    logout,
    askLogin,
    cancelLogin,
    onLoginChange
  }
})
