<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import client, { ok } from '@/api/client'
import { useChanges } from '@/stores/changes'
import { ApiError, errorMessage } from '@/api/errors'
import { chapterFileURL, libraryPageURL, providerPageURL } from '@/api/urls'
import type { ChapterPages } from '@/api/schemas'
import type { components } from '@/api/mangal'
import { num } from '@/composables/format'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import { useSlugRoute } from '@/composables/slugRoute'
import {
  anchorAt,
  anchorShift,
  clampPage,
  keyAction,
  keyHelp,
  loadIncognito,
  loadPosition,
  loadSettings,
  modes,
  newer,
  fits,
  neighbors,
  nextFit,
  preload,
  saveIncognito,
  savePosition,
  saveSettings,
  spreadOf,
  spreads,
  spreadStep,
  stripWidth,
  stripZoom,
  unzoomed,
  zoomAt,
  clampPan,
  zoneAction,
  type Action,
  type Anchor,
  type PageSize,
  type Settings,
  type View
} from '@/reader/reader'

type Schemas = components['schemas']
type ReadRequest = Schemas['ReadRequest']

interface ChapterRef {
  key: string
  label: string
  to: RouteLocationRaw
  read: ReadRequest
}

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const toasts = useToasts()
// no progress permission: nothing recorded, as in incognito
const progress = computed(() => useStatus().allows('POST /v1/reads'))

const library = computed(() => route.name === 'read-library')
// the library manga's slug, once loaded
const slug = ref<string>()
useSlugRoute(() => (library.value ? slug.value : undefined))
const mangaKey = computed(() =>
  library.value ? `lib:${route.params.id}` : `${route.params.provider}:${route.params.manga}`
)
const chapterKey = computed(() =>
  library.value
    ? `lib:${route.params.id}:${route.query.path}`
    : `${route.params.provider}:${route.params.manga}:${route.query.volume ?? ''}:${route.query.chapter}`
)

const settings = ref<Settings>(loadSettings(mangaKey.value))
const incognito = ref(loadIncognito())
const title = ref('')
const chapters = ref<ChapterRef[]>([])
const pages = ref<ChapterPages>()
const urls = ref<string[]>([])
const pdf = ref('')
const index = ref(0)
const loading = ref(true)
const error = ref('')
const menu = ref(true)
const help = ref(false)
const prompt = ref<'start' | 'end'>()
const jumpOpen = ref(false)
const jumpTo = ref('')
const recorded = ref(false)
const webtoon = ref<HTMLElement>()
let observer: IntersectionObserver | undefined

const current = computed(() => chapters.value.findIndex((c) => c.key === chapterKey.value))
// the chapters before and after, other files of the same chapter skipped
const near = computed(() => {
  const list = chapters.value
  const i = current.value
  const n = list[i]?.read.chapter
  return neighbors(
    list.filter((c, j) => j === i || c.read.chapter !== n),
    list.filter((c, j) => j < i && c.read.chapter !== n).length
  )
})
const chapter = computed(() => chapters.value[current.value])
const count = computed(() => urls.value.length)
const paged = computed(() => settings.value.mode !== 'webtoon')

// double pages: the sizes the server read, else the images' once loaded
const sizes = ref<PageSize[]>([])
const spreadList = computed(() =>
  spreads(
    urls.value.map((_, i) => sizes.value[i]),
    settings.value.double && paged.value
  )
)
const shown = computed(
  () => spreadList.value[spreadOf(spreadList.value, index.value)] ?? [index.value]
)
// in display order: right to left shows the first page on the right
const displayed = computed(() =>
  settings.value.mode === 'rtl' ? [...shown.value].reverse() : shown.value
)
const preloads = computed(() => {
  if (!paged.value) return []
  const last = shown.value[shown.value.length - 1] ?? index.value
  return preload(last, count.value, 3).filter((i) => !shown.value.includes(i))
})

function sized(i: number, e: Event) {
  const img = e.target as HTMLImageElement
  if (sizes.value[i]?.width || !img.naturalWidth) return
  const next = [...sizes.value]
  next[i] = { width: img.naturalWidth, height: img.naturalHeight }
  if (paged.value) sizes.value = next
  // the pages above may change size: the page asked for, else what's being read, stays
  else if (pinned !== undefined) {
    sizes.value = next
    void nextTick(() => pinned !== undefined && scrollToPage(pinned, false))
  } else void keepPlace(() => (sizes.value = next))
}

const thumbs = ref(false)
const thumbStrip = ref<HTMLElement>()
watch([thumbs, index], async () => {
  if (!thumbs.value) return
  await nextTick()
  thumbStrip.value
    ?.querySelector('.current')
    ?.scrollIntoView({ block: 'nearest', inline: 'center' })
})

watch(settings, (s) => saveSettings(mangaKey.value, s), { deep: true })
watch(incognito, saveIncognito)

type LibraryChapters = Schemas['LibraryChapter'][]
type OnlineChapters = Schemas['ProviderChapter'][]

function libraryRefs(id: number, list: LibraryChapters): ChapterRef[] {
  const sorted = [...list].sort(
    (a, b) => a.download.volume - b.download.volume || a.download.chapter - b.download.chapter
  )
  return sorted.map((c) => {
    const d = c.download
    return {
      key: `lib:${id}:${d.path}`,
      label: `${num(d.chapter)}${d.chapter_title ? ` · ${d.chapter_title}` : ''}`,
      to: {
        name: 'read-library',
        params: { id, slug: slug.value || undefined },
        query: { path: d.path }
      },
      read: {
        provider: d.provider,
        manga_id: d.manga_id,
        manga_title: d.manga_title,
        volume: d.volume,
        chapter: d.chapter,
        chapter_title: d.chapter_title,
        chapter_url: d.chapter_url,
        library_manga: id
      }
    }
  })
}

// the library manga of the one read online, if any
let inLibrary: number | undefined
function onlineRefs(provider: string, mangaID: string, list: OnlineChapters): ChapterRef[] {
  // in reading order: the providers list them their way
  const ordered = [...list].sort((a, b) => a.number - b.number || a.volume - b.volume)
  return ordered.map((c) => ({
    key: `${provider}:${mangaID}:${c.volume}:${c.number}`,
    label: `${num(c.number)}${c.title ? ` · ${c.title}` : ''}`,
    // a downloaded one opens from the library
    to:
      c.downloaded && c.path && inLibrary
        ? { name: 'read-library', params: { id: inLibrary }, query: { path: c.path } }
        : {
            name: 'read-online',
            params: { provider, manga: mangaID },
            query: { chapter: String(c.number), volume: String(c.volume) }
          },
    read: {
      provider,
      manga_id: mangaID,
      manga_title: title.value,
      volume: c.volume,
      chapter: c.number,
      chapter_title: c.title,
      chapter_url: c.url
    }
  }))
}

async function loadLibrary() {
  const id = Number(route.params.id)
  const path = String(route.query.path ?? '')
  // one of the chapter's versions, read without switching to it
  const version = route.query.version !== undefined ? Number(route.query.version) : undefined
  const [list, pg, detail] = await Promise.all([
    ok(client.GET('/v1/library/mangas/{id}/chapters', { params: { path: { id } } })),
    ok(
      client.GET('/v1/library/mangas/{id}/pages', {
        params: { path: { id }, query: { path, version } }
      })
    ),
    ok(client.GET('/v1/library/mangas/{id}', { params: { path: { id } } }))
  ])
  slug.value = detail.manga.slug
  chapters.value = libraryRefs(id, list)
  title.value = list[0]?.download.manga_title ?? ''
  pages.value = pg
  sizes.value = pg.pages.map((p) => ({ width: p.width, height: p.height }))
  if (pg.pdf) {
    // a blob url: the API's answers are sandboxed (CSP), which a pdf viewer can't run in
    const res = await fetch(chapterFileURL(id, path, true, version))
    if (!res.ok) throw new ApiError(res.status, undefined, res.statusText)
    pdf.value = URL.createObjectURL(await res.blob())
    urls.value = []
  } else {
    urls.value = pg.pages.map((p) => libraryPageURL(id, path, p.index, version, pg.key))
  }
}

async function loadOnline() {
  const provider = String(route.params.provider)
  const mangaID = String(route.params.manga)
  const number = Number(route.query.chapter)
  const volume =
    route.query.volume !== undefined && route.query.volume !== ''
      ? Number(route.query.volume)
      : undefined
  const [list, pg, pm] = await Promise.all([
    ok(
      client.GET('/v1/providers/{provider}/chapters', {
        params: { path: { provider }, query: { manga_id: mangaID } }
      })
    ),
    ok(
      client.GET('/v1/providers/{provider}/pages', {
        params: { path: { provider }, query: { manga_id: mangaID, chapter: number, volume } }
      })
    ),
    ok(
      client.GET('/v1/providers/{provider}/manga', {
        params: { path: { provider }, query: { manga_id: mangaID } }
      })
    )
  ])
  title.value = pm.manga.title
  inLibrary = pm.library
  chapters.value = onlineRefs(provider, mangaID, list)
  // a chapter asked without its volume: the first with the number
  if (volume === undefined) {
    const c = list.find((x) => x.number === number)
    if (c) router.replace({ query: { ...route.query, volume: String(c.volume) } })
  }
  pages.value = pg
  sizes.value = []
  urls.value = pg.pages.map((p) =>
    providerPageURL(
      provider,
      mangaID,
      number,
      volume ?? list.find((x) => x.number === number)?.volume,
      p.index
    )
  )
}

// the next chapter's first pages, loaded near this one's end so it opens at once
// (serve.reader_ahead: nobody's, the library's, or the ones read online too)
const AHEAD = 3
let warmed = ''
async function warmNext() {
  const ahead = useStatus().me?.reader_ahead
  const next = near.value.next
  const to = next?.to as { name: string; params: { id?: number }; query: { path?: string } }
  const downloaded = to?.name === 'read-library'
  if (ahead !== 'all' && !(ahead === 'library' && downloaded)) return
  if (!next || loading.value || !count.value || index.value < count.value - 1 - AHEAD) return
  if (warmed === next.key) return
  warmed = next.key
  const { chapter: number, volume } = next.read
  const id = Number(to.params.id)
  const provider = String(route.params.provider)
  const mangaID = String(route.params.manga)
  const path = String(to.query.path ?? '')
  try {
    const pg = downloaded
      ? await ok(
          client.GET('/v1/library/mangas/{id}/pages', { params: { path: { id }, query: { path } } })
        )
      : await ok(
          client.GET('/v1/providers/{provider}/pages', {
            params: { path: { provider }, query: { manga_id: mangaID, chapter: number, volume } }
          })
        )
    if (pg.pdf || warmed !== next.key) return
    for (const p of pg.pages.slice(0, AHEAD)) {
      new Image().src = downloaded
        ? libraryPageURL(id, path, p.index, undefined, pg.key)
        : providerPageURL(provider, mangaID, number, volume, p.index)
    }
  } catch {
    // opening it says why
  }
}
watch([index, loading], warmNext)

// the chapter's file moved while it's read (its volume became one file): read already or not,
// it's the same reading
let moved = false

// the library changed: the chapters downloaded meanwhile (download.ahead) are next, and the one
// being read may be in another file
async function refreshChapters() {
  if (loading.value || error.value) return
  const asked = chapterKey.value
  const was = chapter.value?.read
  let list: ChapterRef[]
  try {
    if (library.value) {
      const id = Number(route.params.id)
      const res = await ok(
        client.GET('/v1/library/mangas/{id}/chapters', { params: { path: { id } } })
      )
      list = libraryRefs(id, res)
    } else {
      const provider = String(route.params.provider)
      const mangaID = String(route.params.manga)
      const query = { manga_id: mangaID, cached: true }
      // the kept list, never asking the site; empty (204) without one
      const res = await ok(
        client.GET('/v1/providers/{provider}/chapters', { params: { path: { provider }, query } })
      )
      if (!res?.length) return
      list = onlineRefs(provider, mangaID, res)
    }
  } catch {
    // the list it has stays
    return
  }
  if (asked !== chapterKey.value || loading.value) return
  if (library.value && was && !list.some((c) => c.key === asked)) {
    const now = list.find((c) => c.read.chapter === was.chapter && c.read.volume === was.volume)
    if (!now) return
    const { path } = (now.to as { query: { path: string } }).query
    moved = recorded.value
    router.replace({ query: { ...route.query, path, page: String(index.value + 1) } })
    return
  }
  chapters.value = list
}

async function load() {
  loading.value = true
  error.value = ''
  prompt.value = undefined
  recorded.value = moved
  moved = false
  if (pdf.value) URL.revokeObjectURL(pdf.value)
  pdf.value = ''
  settings.value = loadSettings(mangaKey.value)
  try {
    if (library.value) await loadLibrary()
    else await loadOnline()
    const asked = route.query.page === 'last' ? count.value : Number(route.query.page ?? 0)
    const saved = newer(loadPosition(chapterKey.value), await remotePosition(chapterKey.value)).page
    index.value = clampPage(asked || (saved < count.value - 1 ? saved + 1 : 1), count.value)
    if (pdf.value) record()
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
  await nextTick()
  setupWebtoon()
  if (settings.value.mode === 'webtoon') scrollToPage(index.value, false)
}

// not on the slug's replace (useSlugRoute)
watch(() => JSON.stringify([{ ...route.params, slug: undefined }, route.query]), load)
onMounted(load)

async function record() {
  if (recorded.value || incognito.value || !progress.value || !chapter.value) return
  recorded.value = true
  try {
    const res = await ok(client.POST('/v1/reads', { body: chapter.value.read }))
    if (res.error) toasts.push('warning', t('reader.not_synced', { error: res.error }), 6000)
    if (res.note) toasts.push('info', t('reader.not_in_history', { note: res.note }), 4000)
    else if (res.synced.length)
      toasts.push('success', t('reader.synced', { trackers: res.synced.join(', ') }), 3000)
  } catch (e) {
    recorded.value = false
    const perm = e instanceof ApiError && e.needsLogin
    toasts.push(
      'warning',
      t(perm ? 'reader.not_recorded_perm' : 'reader.not_recorded', { error: errorMessage(e) }),
      6000
    )
  }
}

// the position on the server, for another device to resume; none when it can't be read
async function remotePosition(chapter: string) {
  try {
    const p = await ok(client.GET('/v1/reader/position', { params: { query: { chapter } } }))
    if (p.found && p.updated) return { page: p.page, at: Date.parse(p.updated) }
  } catch {
    // offline or no read scope: the browser's position
  }
  return undefined
}

// the page goes to the server a moment after it settles (not on every page turn), and
// right away when the chapter is left; not in incognito
let pending: { chapter: string; page: number; pages: number; at: number } | undefined
let pushTimer: ReturnType<typeof setTimeout> | undefined
const changes = useChanges()
watch(() => changes.version, refreshChapters)
let saving: Promise<unknown> | undefined
function pushPosition() {
  clearTimeout(pushTimer)
  const p = pending
  pending = undefined
  if (!p) return
  saving = client
    .PUT('/v1/reader/position', {
      body: {
        chapter: p.chapter,
        page: p.page,
        pages: p.pages,
        updated: new Date(p.at).toISOString()
      }
    })
    .catch(() => {})
}

watch(index, (i) => {
  const at = Date.now()
  savePosition(chapterKey.value, i, at)
  if (!incognito.value && progress.value) {
    if (pending && pending.chapter !== chapterKey.value) pushPosition()
    pending = { chapter: chapterKey.value, page: i, pages: count.value, at }
    clearTimeout(pushTimer)
    pushTimer = setTimeout(pushPosition, 1500)
  }
})
watch(shown, (pages) => {
  // zoomed out stays so for the next pages
  if (view.value.scale > 1) view.value = { ...unzoomed }
  if (count.value && pages.includes(count.value - 1)) record()
})

function go(i: number) {
  index.value = Math.min(Math.max(i, 0), Math.max(0, count.value - 1))
  prompt.value = undefined
  if (settings.value.mode === 'webtoon') scrollToPage(index.value)
  else window.scrollTo({ top: 0 })
}

function openChapter(c: ChapterRef | undefined, last = false) {
  if (!c) return
  prompt.value = undefined
  const to = c.to as {
    name: string
    params: Record<string, unknown>
    query: Record<string, string>
  }
  // from a site to the library's file: the manga is read the same way
  if (!library.value && to.name === 'read-library')
    saveSettings(`lib:${to.params.id}`, settings.value)
  router.replace({
    ...to,
    query: { ...to.query, ...(last ? { page: 'last' } : { page: '1' }) }
  } as RouteLocationRaw)
}

function back() {
  if (window.history.length > 1) router.back()
  else if (library.value)
    router.push({ name: 'library-manga', params: { id: route.params.id, slug: route.params.slug } })
  else
    router.push({
      name: 'provider-manga',
      params: { provider: route.params.provider, manga: route.params.manga }
    })
}

function act(a: Action) {
  switch (a) {
    case 'next':
    case 'prev':
    case 'first':
    case 'last': {
      if (prompt.value && (a === 'next' || a === 'prev')) {
        if (prompt.value === 'end' && a === 'next') return openChapter(near.value.next)
        if (prompt.value === 'start' && a === 'prev') return openChapter(near.value.prev, true)
        prompt.value = undefined
        return
      }
      const r = spreadStep(spreadList.value, index.value, a)
      if (r.edge === 'end') {
        prompt.value = 'end'
        record()
      } else if (r.edge === 'start') prompt.value = 'start'
      else go(r.index)
      return
    }
    case 'next-chapter':
      return openChapter(near.value.next)
    case 'prev-chapter':
      return openChapter(near.value.prev)
    case 'menu':
      menu.value = !menu.value
      return
    case 'help':
      help.value = !help.value
      return
    case 'close':
      if (help.value || jumpOpen.value || prompt.value) {
        help.value = jumpOpen.value = false
        prompt.value = undefined
      } else back()
      return
    case 'fit':
      setFit(nextFit(settings.value.fit))
      return
    case 'fullscreen':
      if (document.fullscreenElement) document.exitFullscreen()
      else document.documentElement.requestFullscreen?.().catch(() => {})
      return
    case 'jump':
      menu.value = true
      jumpOpen.value = true
      jumpTo.value = String(index.value + 1)
      return
    case 'mode-ltr':
    case 'mode-rtl':
    case 'mode-webtoon':
      setMode(a.slice(5) as Settings['mode'])
      return
    case 'double':
      settings.value.double = !settings.value.double
      return
    case 'thumbnails':
      thumbs.value = !thumbs.value
      return
    case 'zoom-in':
      zoomBy(1.25)
      return
    case 'zoom-out':
      zoomBy(1 / 1.25)
      return
    case 'zoom-reset':
      if (paged.value) view.value = { ...unzoomed }
      else keepPlace(() => (settings.value.zoom = 1))
      return
  }
}

// the page images there are, by index
const images = () => [
  ...((paged.value ? pagedEl.value : webtoon.value)?.querySelectorAll('img[data-index]') ?? [])
]
// what's at the point of the screen (its middle) stays there through a change of the pages' size
function placeAt(x = window.innerWidth / 2, y = window.innerHeight / 2) {
  return anchorAt(
    images().map((el) => el.getBoundingClientRect()),
    x,
    y
  )
}
function backTo(a: Anchor | undefined) {
  const el = a && images()[a.index]
  if (!el) return
  const { x, y } = anchorShift(a, el.getBoundingClientRect())
  window.scrollBy({ left: x, top: y, behavior: 'instant' })
}
async function keepPlace(change: () => void, x?: number, y?: number) {
  const a = placeAt(x, y)
  change()
  await nextTick()
  backTo(a)
}
function setFit(f: Settings['fit']) {
  void keepPlace(() => (settings.value.fit = f))
}
function zoomBy(factor: number, x?: number, y?: number) {
  if (paged.value) view.value = clamped(zoomAt(view.value, factor))
  else void keepPlace(() => (settings.value.zoom = stripZoom(settings.value.zoom, factor)), x, y)
}
const zoomed = computed(() =>
  Math.round((paged.value ? view.value.scale : settings.value.zoom) * 100)
)
// the window resized, the phone turned: the place before it
let place: Anchor | undefined
function onScroll() {
  // scrolled by hand
  if (!gliding && Math.abs(window.scrollY - ours) > 1) pinned = undefined
  onWebtoonEnd()
  if (!paged.value) place = placeAt()
}
function onResize() {
  if (!paged.value && place)
    backTo({ ...place, x: window.innerWidth / 2, y: window.innerHeight / 2 })
}

function setMode(m: Settings['mode']) {
  settings.value.mode = m
  view.value = { ...unzoomed }
  nextTick(() => {
    setupWebtoon()
    if (m === 'webtoon') scrollToPage(index.value, false)
  })
}

function onKey(e: KeyboardEvent) {
  const el = e.target as HTMLElement | null
  if (el && ['INPUT', 'SELECT', 'TEXTAREA'].includes(el.tagName)) {
    if (e.key === 'Escape') (el as HTMLInputElement).blur()
    return
  }
  if (e.ctrlKey || e.metaKey || e.altKey) return
  const a = keyAction(e.key, settings.value.mode)
  if (!a) return
  e.preventDefault()
  act(a)
}

function onTap(e: MouseEvent) {
  // a drag or a pinch isn't a tap; zoomed, taps don't turn the page
  if (dragged || view.value.scale > 1) {
    dragged = false
    return
  }
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  act(zoneAction(e.clientX - rect.left, rect.width, settings.value.mode))
}

// zoom of the paged images: pinch, ctrl+wheel, double-click the middle, + - 0; a drag
// moves the zoomed image
const view = ref<View>({ ...unzoomed })
const pagedEl = ref<HTMLElement>()
const pointers = new Map<number, { x: number; y: number }>()
let dragged = false
let lastPinch: { d: number; x: number; y: number } | undefined

// center is the point relative to the container's center
function center(x: number, y: number) {
  const r = pagedEl.value?.getBoundingClientRect()
  return r ? { x: x - r.left - r.width / 2, y: y - r.top - r.height / 2 } : { x: 0, y: 0 }
}
function clamped(v: View): View {
  const r = pagedEl.value?.getBoundingClientRect()
  return r ? clampPan(v, r.width, r.height) : v
}
function pinch() {
  const [a, b] = [...pointers.values()]
  if (!a || !b) return undefined
  return { d: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }
}
function onPointerDown(e: PointerEvent) {
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
  if (pointers.size === 2) lastPinch = pinch()
}
function onPointerMove(e: PointerEvent) {
  const prev = pointers.get(e.pointerId)
  if (!prev) return
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
  if (pointers.size === 2 && lastPinch) {
    const p = pinch()
    if (!p || !lastPinch.d) return
    if (!paged.value) {
      zoomBy(p.d / lastPinch.d, p.x, p.y)
      lastPinch = p
      dragged = true
      return
    }
    const c = center(p.x, p.y)
    const v = zoomAt(view.value, p.d / lastPinch.d, c.x, c.y)
    view.value = clamped(
      v.scale > 1 ? { ...v, x: v.x + p.x - lastPinch.x, y: v.y + p.y - lastPinch.y } : v
    )
    lastPinch = p
    dragged = true
  } else if (paged.value && pointers.size === 1 && view.value.scale > 1) {
    const dx = e.clientX - prev.x
    const dy = e.clientY - prev.y
    if (Math.abs(dx) + Math.abs(dy) > 0) {
      view.value = clamped({ ...view.value, x: view.value.x + dx, y: view.value.y + dy })
      dragged = true
    }
  }
}
function onPointerUp(e: PointerEvent) {
  pointers.delete(e.pointerId)
  if (pointers.size < 2) lastPinch = undefined
}
function onWheel(e: WheelEvent) {
  if (!e.ctrlKey) return
  e.preventDefault()
  const c = center(e.clientX, e.clientY)
  view.value = clamped(zoomAt(view.value, Math.exp(-e.deltaY * 0.01), c.x, c.y))
}
function onDoubleClick(e: MouseEvent) {
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  if (
    view.value.scale <= 1 &&
    zoneAction(e.clientX - rect.left, rect.width, settings.value.mode) !== 'menu'
  )
    return
  // the two clicks toggled the menu twice
  const c = center(e.clientX, e.clientY)
  view.value = view.value.scale !== 1 ? { ...unzoomed } : clamped(zoomAt(view.value, 2.5, c.x, c.y))
}
const zoomStyle = computed(() =>
  view.value.scale === 1
    ? {}
    : { transform: `translate(${view.value.x}px, ${view.value.y}px) scale(${view.value.scale})` }
)

function submitJump() {
  jumpOpen.value = false
  go(clampPage(Number(jumpTo.value), count.value))
}

// webtoon: the page crossing the middle of the screen is the current one
function setupWebtoon() {
  observer?.disconnect()
  observer = undefined
  if (settings.value.mode !== 'webtoon' || !webtoon.value) return
  observer = new IntersectionObserver(
    (entries) => {
      if (pinned !== undefined) return
      for (const en of entries) {
        if (!en.isIntersecting) continue
        const i = Number((en.target as HTMLElement).dataset.index)
        if (Number.isFinite(i) && i !== index.value) index.value = i
      }
    },
    { rootMargin: '-50% 0px -50% 0px' }
  )
  webtoon.value.querySelectorAll('img[data-index]').forEach((img) => observer!.observe(img))
}

// the page asked for (opened on, jumped to) until it's scrolled by hand: the ones above load
// after it, and the page in the middle says nothing yet
let pinned: number | undefined
let ours = 0
let gliding: ReturnType<typeof setTimeout> | undefined
function release() {
  clearTimeout(gliding)
  gliding = pinned = undefined
}
function scrollToPage(i: number, smooth = true) {
  release()
  pinned = i
  if (smooth) gliding = setTimeout(release, 1200)
  const img = webtoon.value?.querySelector(`img[data-index="${i}"]`)
  img?.scrollIntoView({ behavior: smooth ? 'smooth' : 'instant', block: 'start' })
  ours = window.scrollY
}

function onWebtoonEnd() {
  if (settings.value.mode !== 'webtoon') return
  const el = document.scrollingElement
  if (el && el.scrollTop + el.clientHeight >= el.scrollHeight - 4 && count.value) {
    record()
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKey)
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('resize', onResize)
  window.addEventListener('wheel', onWheelWindow, { passive: false })
})
// ctrl+wheel zooms the page, not the browser
function onWheelWindow(e: WheelEvent) {
  release()
  if (!e.ctrlKey) return
  if (paged.value) {
    if (pagedEl.value?.contains(e.target as Node)) onWheel(e)
  } else if (webtoon.value?.contains(e.target as Node)) {
    e.preventDefault()
    zoomBy(Math.exp(-e.deltaY * 0.002), e.clientX, e.clientY)
  }
}
onUnmounted(() => {
  pushPosition()
  // the page gone back to may have asked before it was saved
  void saving?.then(() => changes.bump())
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('scroll', onScroll)
  window.removeEventListener('resize', onResize)
  window.removeEventListener('wheel', onWheelWindow)
  observer?.disconnect()
  if (pdf.value) URL.revokeObjectURL(pdf.value)
})

const bg = computed(() => `var(--mg-reader-${settings.value.background})`)
// a webtoon page: its width by the fit and the zoom, its height guessed before it loads
function stripStyle(i: number) {
  const known = (s?: PageSize) => !!s?.width && !!s.height
  // one not loaded yet: as another of the chapter
  const s = known(sizes.value[i]) ? sizes.value[i] : sizes.value.find(known)
  return {
    width: stripWidth(settings.value.fit, settings.value.zoom, s?.width),
    aspectRatio: s ? `${s.width} / ${s.height}` : '2 / 3'
  }
}
const imgClass = computed(() => `fit-${settings.value.fit}${shown.value.length > 1 ? ' half' : ''}`)
document.title = t('reader.doc_title')
watch([title, chapter], () => {
  document.title = `${title.value}${chapter.value ? ` ${chapter.value.label}` : ''} · mangal`
})
</script>

<template>
  <div
    class="reader"
    data-bs-theme="dark"
    :style="{ background: bg }"
    data-test="reader"
    :data-mode="settings.mode"
  >
    <!-- toolbar -->
    <div
      class="reader-bar top d-flex flex-wrap align-items-center gap-2 px-2 py-1"
      :class="{ away: !menu }"
      :inert="!menu"
      data-test="reader-bar"
    >
      <button class="btn btn-sm btn-outline-light" :title="t('reader.back')" @click="back">
        <i class="bi bi-arrow-left" />
      </button>
      <span class="text-truncate small me-auto" style="max-width: 40vw">
        <strong>{{ title }}</strong>
        <span v-if="chapter"> · {{ chapter.label }}</span>
      </span>
      <select
        class="form-select form-select-sm w-auto"
        :value="chapterKey"
        :title="t('reader.chapter')"
        @change="
          openChapter(chapters.find((c) => c.key === ($event.target as HTMLSelectElement).value))
        "
      >
        <option v-for="c in chapters" :key="c.key" :value="c.key">{{ c.label }}</option>
      </select>
      <div class="btn-group btn-group-sm" role="group" :aria-label="t('reader.mode')">
        <button
          v-for="m in modes"
          :key="m"
          class="btn"
          :class="settings.mode === m ? 'btn-light' : 'btn-outline-light'"
          :data-test="`mode-${m}`"
          @click="setMode(m)"
        >
          {{ t(`reader.modes.${m}`) }}
        </button>
      </div>
      <select
        :value="settings.fit"
        class="form-select form-select-sm w-auto"
        :title="t('reader.fit_tip')"
        data-test="reader-fit"
        @change="setFit(($event.target as HTMLSelectElement).value as Settings['fit'])"
      >
        <option v-for="f in fits" :key="f" :value="f">{{ t(`reader.fits.${f}`) }}</option>
      </select>
      <div v-if="!pdf" class="btn-group btn-group-sm" role="group" :aria-label="t('reader.zoom')">
        <button
          class="btn btn-outline-light"
          :title="t('versions.compare.zoom_out')"
          :aria-label="t('versions.compare.zoom_out')"
          data-test="zoom-out"
          @click="act('zoom-out')"
        >
          <i class="bi bi-dash-lg" />
        </button>
        <button
          class="btn btn-outline-light"
          :title="t('reader.zoom_reset')"
          data-test="zoom-reset"
          @click="act('zoom-reset')"
        >
          {{ zoomed }}%
        </button>
        <button
          class="btn btn-outline-light"
          :title="t('versions.compare.zoom_in')"
          :aria-label="t('versions.compare.zoom_in')"
          data-test="zoom-in"
          @click="act('zoom-in')"
        >
          <i class="bi bi-plus-lg" />
        </button>
      </div>
      <select
        v-model="settings.background"
        class="form-select form-select-sm w-auto"
        :title="t('reader.background')"
      >
        <option value="black">{{ t('reader.bg.black') }}</option>
        <option value="gray">{{ t('reader.bg.gray') }}</option>
        <option value="white">{{ t('reader.bg.white') }}</option>
      </select>
      <div
        v-if="progress"
        class="form-check form-switch mb-0 small text-light"
        :title="t('reader.incognito')"
      >
        <input
          id="incog"
          v-model="incognito"
          class="form-check-input"
          type="checkbox"
          data-test="incognito"
        />
        <label class="form-check-label" for="incog"><i class="bi bi-incognito" /></label>
      </div>
      <button
        v-if="!pdf"
        class="btn btn-sm"
        :disabled="!paged"
        :class="settings.double ? 'btn-light' : 'btn-outline-light'"
        :title="t('reader.double')"
        data-test="double"
        @click="act('double')"
      >
        <i class="bi bi-book-half" />
      </button>
      <button
        class="btn btn-sm btn-outline-light"
        :title="t('reader.fullscreen')"
        @click="act('fullscreen')"
      >
        <i class="bi bi-arrows-fullscreen" />
      </button>
      <button class="btn btn-sm btn-outline-light" :title="t('reader.help')" @click="help = !help">
        <i class="bi bi-question-lg" />
      </button>
    </div>

    <div v-if="loading" class="text-light p-4">
      <span class="spinner-border spinner-border-sm me-2" />{{ t('reader.loading') }}
    </div>
    <div v-else-if="error" class="alert alert-danger text-break m-3">{{ error }}</div>

    <iframe v-else-if="pdf" :src="pdf" class="reader-pdf" :title="t('reader.pdf')" />

    <!-- paged -->
    <div
      v-else-if="settings.mode !== 'webtoon'"
      ref="pagedEl"
      class="reader-page"
      :class="{ zoomed: view.scale > 1 }"
      data-test="reader-paged"
      @click="onTap"
      @dblclick="onDoubleClick"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
    >
      <div class="reader-zoom" :style="zoomStyle" :data-spread="shown.length">
        <img
          v-for="i in displayed"
          :key="urls[i]"
          :src="urls[i]"
          :data-index="i"
          :class="imgClass"
          :alt="t('reader.page', { n: i + 1 })"
          :data-test="i === index ? 'reader-image' : 'reader-image-2'"
          draggable="false"
          @load="sized(i, $event)"
        />
      </div>
      <img
        v-for="i in preloads"
        :key="'p' + i"
        :src="urls[i]"
        class="d-none"
        alt=""
        loading="eager"
        @load="sized(i, $event)"
      />
    </div>

    <!-- webtoon -->
    <div
      v-else
      ref="webtoon"
      class="reader-strip"
      data-test="reader-webtoon"
      @click="onTap"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
    >
      <img
        v-for="(u, i) in urls"
        :key="u"
        :src="u"
        :data-index="i"
        :style="stripStyle(i)"
        :alt="t('reader.page', { n: i + 1 })"
        loading="lazy"
        @load="sized(i, $event)"
      />
    </div>

    <button
      type="button"
      class="reader-menu btn btn-sm"
      :class="{ away: menu }"
      :inert="menu"
      :title="t('reader.show_menu')"
      :aria-label="t('reader.show_menu')"
      data-test="reader-menu"
      @click="menu = true"
    >
      <i class="bi bi-three-dots" />
    </button>

    <!-- bottom bar: thumbnails, page -->
    <div
      v-if="count"
      class="reader-bar bottom px-2 py-1"
      :class="{ away: !menu }"
      :inert="!menu"
      data-test="reader-bottom"
    >
      <div
        v-if="thumbs"
        ref="thumbStrip"
        class="reader-thumbs d-flex gap-1 pb-1"
        :style="settings.mode === 'rtl' ? 'flex-direction: row-reverse' : ''"
        data-test="reader-thumbs"
      >
        <button
          v-for="(u, i) in urls"
          :key="'t' + u"
          class="btn p-0 border-0 position-relative"
          :class="{ current: shown.includes(i) }"
          :title="t('reader.page', { n: i + 1 })"
          @click="go(i)"
        >
          <img :src="u" loading="lazy" alt="" />
          <span class="thumb-n">{{ i + 1 }}</span>
        </button>
      </div>
      <div class="d-flex align-items-center gap-2">
        <button
          class="btn btn-sm btn-outline-light"
          :disabled="!near.prev"
          :title="t('reader.prev_chapter')"
          @click="act('prev-chapter')"
        >
          <i class="bi bi-skip-start" />
        </button>
        <input
          type="range"
          class="form-range flex-grow-1"
          min="1"
          :max="count"
          :value="index + 1"
          :style="settings.mode === 'rtl' ? 'direction: rtl' : ''"
          @change="go(Number(($event.target as HTMLInputElement).value) - 1)"
        />
        <form v-if="jumpOpen" class="d-flex" @submit.prevent="submitJump">
          <input
            v-model="jumpTo"
            type="number"
            min="1"
            :max="count"
            class="form-control form-control-sm"
            style="width: 5rem"
            autofocus
          />
        </form>
        <button
          v-else
          class="btn btn-sm btn-outline-light text-nowrap"
          :title="t('reader.jump')"
          data-test="reader-page"
          @click="act('jump')"
        >
          {{ shown.length > 1 ? `${shown[0]! + 1}-${shown[1]! + 1}` : index + 1 }} / {{ count }}
        </button>
        <button
          class="btn btn-sm"
          :class="thumbs ? 'btn-light' : 'btn-outline-light'"
          :title="t('reader.thumbnails')"
          data-test="thumbnails"
          @click="act('thumbnails')"
        >
          <i class="bi bi-grid-3x2" />
        </button>
        <button
          class="btn btn-sm btn-outline-light"
          :disabled="!near.next"
          :title="t('reader.next_chapter')"
          @click="act('next-chapter')"
        >
          <i class="bi bi-skip-end" />
        </button>
      </div>
    </div>

    <!-- end / start of chapter -->
    <div v-if="prompt" class="reader-prompt card text-bg-dark shadow" data-test="reader-prompt">
      <div class="card-body">
        <template v-if="prompt === 'end'">
          <p class="mb-2">{{ t('reader.end', { label: chapter?.label }) }}</p>
          <button
            v-if="near.next"
            class="btn btn-primary btn-sm me-2"
            data-test="next-chapter"
            @click="openChapter(near.next)"
          >
            {{ t('reader.prompt_next', { label: near.next.label }) }}
          </button>
          <span v-else class="text-secondary me-2">{{ t('reader.last') }}</span>
        </template>
        <template v-else>
          <p class="mb-2">{{ t('reader.start', { label: chapter?.label }) }}</p>
          <button
            v-if="near.prev"
            class="btn btn-primary btn-sm me-2"
            @click="openChapter(near.prev, true)"
          >
            {{ t('reader.prompt_previous', { label: near.prev.label }) }}
          </button>
          <span v-else class="text-secondary me-2">{{ t('reader.first') }}</span>
        </template>
        <button class="btn btn-outline-light btn-sm" @click="prompt = undefined">
          {{ t('reader.stay') }}
        </button>
      </div>
    </div>

    <!-- help -->
    <div v-if="help" class="reader-prompt card text-bg-dark shadow" data-test="reader-help">
      <div class="card-body small">
        <h6>{{ t('reader.keys', { mode: settings.mode }) }}</h6>
        <table class="table table-sm table-dark mb-2">
          <tbody>
            <tr v-for="[k, what] in keyHelp(settings.mode)" :key="k">
              <td class="text-nowrap">
                <kbd>{{ k }}</kbd>
              </td>
              <td>{{ what }}</td>
            </tr>
          </tbody>
        </table>
        <p class="text-secondary mb-2">{{ t('reader.help_note') }}</p>
        <button class="btn btn-outline-light btn-sm" @click="help = false">
          {{ t('reader.close') }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.reader {
  min-height: 100vh;
  color: var(--mg-reader-text);
}
.reader-bar {
  position: fixed;
  left: 0;
  right: 0;
  z-index: 10;
  background: var(--mg-reader-bar);
  transition:
    opacity 0.2s,
    transform 0.2s;
}
.reader-bar.top {
  top: 0;
}
.reader-bar.bottom {
  bottom: 0;
}
/* a tap in the middle: both bars slide out and fade, a faint button stays to bring them back */
.reader-bar.away {
  opacity: 0;
  pointer-events: none;
}
.reader-bar.top.away {
  transform: translateY(-100%);
}
.reader-bar.bottom.away {
  transform: translateY(100%);
}
.reader-menu {
  position: fixed;
  top: 0.5rem;
  right: 0.5rem;
  z-index: 10;
  color: var(--mg-reader-text);
  background: var(--mg-reader-bar);
  opacity: 0.35;
  transition: opacity 0.2s;
}
.reader-menu:hover,
.reader-menu:focus-visible {
  opacity: 1;
}
.reader-menu.away {
  opacity: 0;
  pointer-events: none;
}
@media (prefers-reduced-motion: reduce) {
  .reader-bar,
  .reader-menu {
    transition: none;
  }
}
.reader-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  user-select: none;
  overflow: hidden;
  /* one finger scrolls a tall page, pinches are the reader's */
  touch-action: pan-y;
}
.reader-page.zoomed {
  touch-action: none;
  cursor: grab;
}
.reader-zoom {
  display: flex;
  align-items: center;
  justify-content: center;
  transform-origin: center;
}
.reader-zoom .half.fit-screen,
.reader-zoom .half.fit-width {
  max-width: 50vw;
  width: auto;
}
.reader-zoom .half.fit-width {
  width: 50vw;
}
.reader-thumbs {
  overflow-x: auto;
}
.reader-thumbs img {
  height: 6rem;
  width: auto;
  display: block;
  opacity: 0.7;
}
.reader-thumbs .current img {
  opacity: 1;
  outline: 2px solid var(--bs-primary);
}
.thumb-n {
  position: absolute;
  bottom: 0;
  right: 2px;
  font-size: 0.7rem;
  color: var(--mg-reader-number);
  text-shadow: 0 0 2px var(--mg-reader-number-shadow);
}
.reader-strip {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  user-select: none;
  /* fingers scroll it, a pinch is the reader's */
  touch-action: pan-x pan-y;
  /* the reader keeps the place itself (keepPlace) */
  overflow-anchor: none;
}
.reader-strip img {
  display: block;
  flex-shrink: 0;
  max-width: none;
  /* wider than the screen it starts at its edge, all of it in reach */
  margin-inline: auto;
  min-height: 2rem;
}
.reader-pdf {
  width: 100vw;
  height: 100vh;
  border: 0;
}
.fit-screen {
  max-width: 100vw;
  max-height: 100vh;
  object-fit: contain;
}
.fit-width {
  width: 100vw;
  height: auto;
}
.fit-height {
  height: 100vh;
  width: auto;
}
.fit-original {
  max-width: none;
}
.reader-prompt {
  position: fixed;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
  z-index: 20;
  max-width: 90vw;
  max-height: 80vh;
  overflow: auto;
}
</style>
