import { ref } from 'vue'
import client, { ok } from '@/api/client'

// the themes, one list (docs/ui-decisions.md "Themes"): id is its [data-mg-theme] (its file in
// assets/theme/ sets the tokens), base Bootstrap's mode under it ([data-bs-theme]), label its
// dictionary key; the picker offers System first, then these in this order
export const themes = [
  { id: 'light', base: 'light', label: 'theme.light', icon: 'bi-sun' },
  { id: 'dark', base: 'dark', label: 'theme.dark', icon: 'bi-moon-stars' }
] as const
export type Theme = (typeof themes)[number]
export const system = 'system'

// the choice is the device's (localStorage, read before the first paint by index.html's
// script, which also needs the base), and the user's (UI pref theme, for a device with none)
const storeKey = 'mangal.theme'
const baseKey = 'mangal.theme-base'
const pref = { params: { path: { key: 'theme' } } }

export const choice = ref<string>(system)
let media: MediaQueryList | undefined

const find = (id: string) => themes.find((x) => x.id === id)

// resolve is the theme a choice shows: System (or one no longer listed) follows the device's
// light or dark
export function resolve(c: string, dark: boolean): Theme {
  return find(c) ?? find(dark ? 'dark' : 'light')!
}

function apply() {
  const th = resolve(choice.value, !!media?.matches)
  const root = document.documentElement
  root.setAttribute('data-bs-theme', th.base)
  root.setAttribute('data-mg-theme', th.id)
}

// initTheme applies the stored choice and follows the device's setting while on System
export function initTheme() {
  const stored = localStorage.getItem(storeKey)
  choice.value = stored && find(stored) ? stored : system
  media = matchMedia('(prefers-color-scheme: dark)')
  media.addEventListener('change', apply)
  apply()
}

function store(c: string) {
  choice.value = find(c) ? c : system
  if (choice.value === system) {
    localStorage.removeItem(storeKey)
    localStorage.removeItem(baseKey)
  } else {
    localStorage.setItem(storeKey, choice.value)
    localStorage.setItem(baseKey, find(choice.value)!.base)
  }
  apply()
}

// setTheme is the user's pick: this device's, and theirs on the server
export function setTheme(c: string) {
  store(c)
  const value = choice.value === system ? null : choice.value
  client.PUT('/v1/me/ui/{key}', { ...pref, body: { value } }).catch(() => {})
}

// loadUserTheme takes the user's choice on a device that has none of its own
export async function loadUserTheme() {
  if (localStorage.getItem(storeKey)) return
  try {
    const r = await ok(client.GET('/v1/me/ui/{key}', pref))
    if (typeof r.value === 'string' && find(r.value) && !localStorage.getItem(storeKey))
      store(r.value)
  } catch {
    // no login or no pref: the device's
  }
}
