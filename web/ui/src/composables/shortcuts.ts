import { computed, ref, shallowReactive, shallowRef, onBeforeUnmount, onMounted } from 'vue'
import { watch, watchEffect, type Directive, type Ref } from 'vue'
import client, { ok } from '@/api/client'

// the keyboard shortcuts of what's on the page, listed by "?" (ShortcutsHelp) while it is. To add
// one: v-shortcut on its button (the key, its badge and its line in "?" at once), or useShortcuts
// for one without a button. The reader and comparing have their own keys.
export interface Shortcut {
  // a key as it's typed, "mod+k" (Ctrl, ⌘ on a Mac), or two one after the other ("g l")
  keys: string
  what: string
  group: 'anywhere' | 'page' | 'go'
  run: () => void
}

const sets = shallowReactive<Readonly<Ref<Shortcut[]>>[]>([])
export const shortcuts = computed(() => sets.flatMap((s) => s.value))

const mac = /Mac|iPhone|iPad/.test(navigator.platform)
// the keys as they're shown, one box each
export const keyCaps = (keys: string) =>
  keys.startsWith('mod+')
    ? [`${mac ? '⌘' : 'Ctrl+'}${keys.slice(4).toUpperCase()}`]
    : keys.split(' ')

// the user's (UI pref): on, whether any key works; shown, whether each is on its button. None
// works until it's read
const pref = { params: { path: { key: 'shortcuts' } } }
interface Settings {
  on: boolean
  shown: boolean
}
const chosen = ref<Settings>()
export const settings = computed(() => chosen.value ?? { on: false, shown: false })
export function setShortcuts(change: Partial<Settings>) {
  chosen.value = { ...settings.value, ...change }
  client.PUT('/v1/me/ui/{key}', { ...pref, body: { value: chosen.value } }).catch(() => {})
}
export async function loadShortcuts() {
  let v: unknown
  try {
    v = (await ok(client.GET('/v1/me/ui/{key}', pref))).value
  } catch {
    // the defaults
  }
  const saved = (v && typeof v === 'object' ? v : {}) as Record<string, unknown>
  chosen.value = { on: saved.on !== false, shown: saved.shown !== false }
}

// the first key of a pair, waiting this long for the second (the menu shows it): escape, any
// other key or a click ends it
const PAIR = 6000
export const waiting = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
function wait(key: string) {
  clearTimeout(timer)
  waiting.value = key
  if (key) timer = setTimeout(wait, PAIR, '')
}
const stop = () => wait('')

// main.css shows the badges by these; after the first key of a pair only what it leads to
watchEffect(() => {
  const root = document.documentElement.classList
  root.toggle('keys-on', settings.value.on && settings.value.shown)
  root.toggle('keys-go', !!waiting.value)
})

// two that can't both work: the same keys, or a key that also starts a pair
export const clashes = (list: Shortcut[]) =>
  list
    .filter((a, i) =>
      list.some((b, j) => (i < j && a.keys === b.keys) || b.keys.startsWith(a.keys + ' '))
    )
    .map((s) => s.keys)
if (import.meta.env.DEV)
  watch(
    shortcuts,
    (list) => {
      const twice = clashes(list)
      if (twice.length) console.warn('shortcuts used twice on this page:', twice.join(', '))
    },
    { flush: 'post' }
  )

// a ticked box or a switch isn't text: the keys go on working after it
const typing = (e: Event) =>
  !!(e.target as Element | null)?.closest?.(
    'input:not([type=checkbox], [type=radio], [type=button]), textarea, select, [contenteditable]'
  )
const popup = '[role=dialog]'
const modifiers = ['Shift', 'Control', 'Alt', 'AltGraph', 'Meta', 'CapsLock']

function onKey(e: KeyboardEvent) {
  if (!settings.value.on || e.defaultPrevented || e.repeat || e.isComposing) return
  if (modifiers.includes(e.key)) return
  // some layouts type [ or / with AltGr, which can come as Ctrl+Alt
  const altGr = e.getModifierState('AltGraph')
  if (e.altKey && !altGr) return
  const mod = (e.ctrlKey || e.metaKey) && !altGr
  if (mod ? e.shiftKey : typing(e)) return stop()
  const key =
    (mod ? 'mod+' : '') + (e.key.length === 1 && !e.shiftKey ? e.key.toLowerCase() : e.key)
  // a wrong second key only ends the pair (it isn't the page's own shortcut)
  const pair = waiting.value && waiting.value !== key ? `${waiting.value} ${key}` : ''
  stop()
  if (pair && key === 'Escape') return e.preventDefault()
  const s = shortcuts.value.find((s) => s.keys === (pair || key))
  const starts = !pair && !s && shortcuts.value.some((s) => s.keys.startsWith(key + ' '))
  if (!s && !starts) return
  e.preventDefault()
  // not over a popup: what's in it could be lost
  if (document.querySelector(popup)) return
  if (s) s.run()
  else wait(key)
}

// the keys are listened to while there's any shortcut
function add(set: Readonly<Ref<Shortcut[]>>) {
  if (!sets.length) {
    document.addEventListener('keydown', onKey)
    document.addEventListener('click', stop)
  }
  sets.push(set)
}
function remove(set: Readonly<Ref<Shortcut[]>>) {
  const i = sets.indexOf(set)
  if (i < 0) return
  sets.splice(i, 1)
  if (sets.length) return
  stop()
  document.removeEventListener('keydown', onKey)
  document.removeEventListener('click', stop)
}

// useShortcuts are the component's shortcuts without a button, while it's on the page
export function useShortcuts(get: () => Shortcut[]) {
  const mine = computed(get)
  onMounted(() => add(mine))
  onBeforeUnmount(() => remove(mine))
}

// v-shortcut="{ keys, what }" on a button: the key clicks it (run instead when given) while it's
// there and enabled, its badge on the corner. Falsy: none. Nothing in a popup gets one. A key
// never writes by itself: its button opens a plan or a form
type OnButton = Pick<Shortcut, 'keys' | 'what'> & Partial<Shortcut>
const buttons = new WeakMap<HTMLElement, { set: Ref<Shortcut[]>; run?: () => void }>()
function put(el: HTMLElement, v: OnButton | undefined | false) {
  let b = buttons.get(el)
  if (!b) {
    if (!v || el.closest(popup)) return
    buttons.set(el, (b = { set: shallowRef([]) }))
    add(b.set)
  }
  const mine = b
  mine.run = v ? v.run : undefined
  const old = mine.set.value[0]
  if (old?.keys === (v ? v.keys : undefined) && old?.what === (v ? v.what : undefined)) return
  if (v) el.dataset.key = v.keys
  else delete el.dataset.key
  const run = () => (el.matches(':disabled') ? undefined : mine.run ? mine.run() : el.click())
  mine.set.value = v ? [{ keys: v.keys, what: v.what, group: v.group ?? 'page', run }] : []
}
export const vShortcut: Directive<HTMLElement, OnButton | undefined | false> = {
  mounted: (el, { value }) => put(el, value),
  updated: (el, { value }) => put(el, value),
  beforeUnmount: (el) => {
    const b = buttons.get(el)
    if (b) remove(b.set)
    buttons.delete(el)
  }
}
