<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import client, { ok } from '@/api/client'
import type { LibraryManga } from '@/api/schemas'
import { coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import ProviderName from '@/components/ProviderName.vue'
import ModalShell from '@/components/ModalShell.vue'
import { useRecentSearches } from '@/stores/recentSearches'
import { useStatus } from '@/stores/status'

// go anywhere by typing (Ctrl+K, or / outside a text box): the library's mangas, the pages, or
// the same words in the providers' search and the settings. pages: the menu's, the ones under
// them are added here
const props = defineProps<{ pages: { name: string; title: string; icon: string }[] }>()
const { t } = useI18n()
const router = useRouter()
const st = useStatus()
const recent = useRecentSearches()

const open = ref(false)
const q = ref('')
const at = ref(0)
const mangas = ref<LibraryManga[]>([])
const loading = ref(false)

const pages = computed(() => [
  ...props.pages,
  { name: 'duplicates', title: t('duplicates.crumb'), icon: 'bi-intersect' },
  ...(st.allows('GET /v1/library/trash')
    ? [{ name: 'trash', title: t('trash.crumb'), icon: 'bi-trash' }]
    : []),
  ...(st.allows('GET /v1/ops')
    ? [{ name: 'ops', title: t('common.operations'), icon: 'bi-arrow-counterclockwise' }]
    : []),
  { name: 'processing-profiles', title: t('profiles.title'), icon: 'bi-sliders' }
])

interface Item {
  key: string
  title: string
  icon?: string
  cover?: string
  // tells the mangas of one title apart
  providers?: string[]
  chapters?: number
  to: RouteLocationRaw
  search?: boolean
}
const groups = computed(() => {
  const text = q.value.trim()
  const has = (s: string) => s.toLowerCase().includes(text.toLowerCase())
  const list: { title: string; items: Item[] }[] = [
    {
      title: t('go_to.library'),
      items: mangas.value.map((m) => ({
        key: `m${m.id}`,
        title: m.title,
        cover: coverURL(m.id),
        providers: [...new Set((m.sources ?? []).map((s) => s.provider))],
        chapters: m.chapters,
        to: { name: 'library-manga', params: { id: m.id } }
      }))
    },
    {
      title: t('go_to.pages'),
      items: pages.value
        .filter((p) => has(p.title))
        .map((p) => ({ key: p.name, title: p.title, icon: p.icon, to: { name: p.name } }))
    }
  ]
  if (text)
    list.push({
      title: t('go_to.more'),
      items: [
        {
          key: 'providers?',
          title: t('go_to.providers', { q: text }),
          icon: 'bi-search',
          to: { name: 'providers', query: { q: text } },
          search: true
        },
        {
          key: 'config?',
          title: t('go_to.settings', { q: text }),
          icon: 'bi-gear',
          to: { name: 'config', query: { q: text } }
        }
      ]
    })
  return list.filter((g) => g.items.length)
})
const items = computed(() => groups.value.flatMap((g) => g.items))

// the library is asked once the typing rests; the mangas found stay until the next ones
let timer: ReturnType<typeof setTimeout> | undefined
let abort: AbortController | undefined
function stop() {
  clearTimeout(timer)
  abort?.abort()
  loading.value = false
}
watch(q, (text) => {
  stop()
  at.value = 0
  if (!text.trim()) {
    mangas.value = []
    return
  }
  loading.value = true
  timer = setTimeout(async () => {
    const ctl = (abort = new AbortController())
    try {
      const r = await ok(
        client.GET('/v1/library/mangas', {
          params: { query: { q: text.trim(), limit: 6 } },
          signal: ctl.signal
        })
      )
      if (!ctl.signal.aborted) mangas.value = r.mangas
    } catch {
      // the pages and the other searches still work
      if (!ctl.signal.aborted) mangas.value = []
    }
    if (!ctl.signal.aborted) loading.value = false
  }, 150)
})

function show() {
  q.value = ''
  at.value = 0
  open.value = true
}
function close() {
  stop()
  open.value = false
}
function go(i?: Item) {
  if (!i) return
  if (i.search) recent.add('mangas', q.value.trim())
  close()
  void router.push(i.to)
}
function move(by: number) {
  const n = items.value.length
  if (!n) return
  at.value = (at.value + by + n) % n
  document.getElementById(`goto-${at.value}`)?.scrollIntoView({ block: 'nearest' })
}

const typing = (e: Event) =>
  (e.target as HTMLElement).closest?.('input, textarea, select, [contenteditable]')
function key(e: KeyboardEvent) {
  const ctrlK = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k'
  const slash = e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !typing(e)
  if (!ctrlK && !slash) return
  // not over another popup: what's in it could be lost
  if (!open.value && document.querySelector('[role=dialog]')) return
  e.preventDefault()
  if (!open.value) show()
}
onMounted(() => document.addEventListener('keydown', key))
onBeforeUnmount(() => {
  document.removeEventListener('keydown', key)
  stop()
})
</script>

<template>
  <span class="corner-slot d-inline-flex">
    <button
      type="button"
      class="btn btn-sm btn-outline-secondary py-0 corner-tab"
      :title="t('go_to.button')"
      :aria-label="t('go_to.button')"
      data-test="goto-open"
      @click="show"
    >
      <i class="bi bi-search" />
    </button>
    <ModalShell :title="t('go_to.title')" :open="open" size="medium" dismissable @close="close">
      <input
        v-model="q"
        type="search"
        class="form-control mb-2"
        :placeholder="t('go_to.placeholder')"
        :aria-label="t('go_to.placeholder')"
        role="combobox"
        aria-expanded="true"
        aria-controls="goto-list"
        :aria-activedescendant="items.length ? `goto-${at}` : undefined"
        autocomplete="off"
        data-test="goto-input"
        @vue:mounted="({ el }: { el: HTMLElement }) => el.focus()"
        @keydown.down.prevent="move(1)"
        @keydown.up.prevent="move(-1)"
        @keydown.enter.prevent="go(items[at])"
      />
      <div id="goto-list" role="listbox" :aria-label="t('go_to.title')">
        <template v-for="g in groups" :key="g.title">
          <div class="small text-secondary px-2 pt-2">{{ g.title }}</div>
          <div
            v-for="i in g.items"
            :id="`goto-${items.indexOf(i)}`"
            :key="i.key"
            class="goto-item d-flex align-items-center gap-2 px-2 py-1 rounded"
            :class="{ 'goto-at': items.indexOf(i) === at }"
            role="option"
            :aria-selected="items.indexOf(i) === at"
            data-test="goto-item"
            @mousemove="at = items.indexOf(i)"
            @click="go(i)"
          >
            <CoverImg v-if="i.cover" size="thumb" :src="i.cover" />
            <i v-else class="bi text-secondary" :class="i.icon" />
            <span class="text-truncate">{{ i.title }}</span>
            <small v-if="i.cover" class="ms-auto text-end text-secondary flex-shrink-0">
              <ProviderName v-for="p in i.providers" :id="p" :key="p" class="d-block" />
              {{ t('library.choices.chapters', i.chapters ?? 0) }}
            </small>
          </div>
        </template>
      </div>
      <p
        v-if="q.trim() && !loading && items.length === 2"
        class="small text-secondary px-2 mt-2 mb-0"
      >
        {{ t('go_to.nothing') }}
      </p>
    </ModalShell>
  </span>
</template>

<style scoped>
.goto-item {
  cursor: pointer;
}
.goto-at {
  background: var(--mg-picked-bg);
}
</style>
