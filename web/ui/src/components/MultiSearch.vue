<script setup lang="ts">
import LoadState from '@/components/LoadState.vue'
import CopyButton from '@/components/CopyButton.vue'
import LoadingBadge from '@/components/LoadingBadge.vue'
import MangaCard from '@/components/MangaCard.vue'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Manga, Provider } from '@/api/schemas'
import SearchBar from '@/components/SearchBar.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { onBeforeRouteLeave } from 'vue-router'
import { errorMessage } from '@/api/errors'
import { loadMetadataSources, useMetadataSources } from '@/composables/metadataSources'
import { searchSite, useMultiSearch } from '@/composables/multiSearch'
import { useProviders } from '@/stores/providers'
import { searchPicksKey, useSearchPicks } from '@/stores/searchPicks'

// the search of the providers, one wherever a manga is searched (the providers page, the
// dialogs): a line per provider with its switch (asked or not) and its own search, and what
// it found under its line: two rows of mangas that scroll sideways, or all of them ("show
// all"); a card click picks the manga. Those with nothing, then the failed ones, go under.
// page: the providers page's own switches, and the search follows the props (its URL);
// else the switches are a copy, for this search only, and nothing is searched until asked.
// open: By id, in a line's own search (page).
// only: that provider alone, without lines, searched right away; one: the provider whose own
// search query is; goes: a pick opens the manga (the cards show the ›)
// sites: the metadata sites instead, with the same lines.
// picked: provider/id, several when more than one can be; covers: a card of a provider that
// lists its manga's covers gets a button for them (opened: the one whose are shown)
const props = defineProps<{
  page?: boolean
  query?: string
  one?: string
  exclude?: string
  only?: string
  picked?: string | string[]
  // the manga already in use (provider/id), marked; currentOff: it can't be picked again
  current?: string
  currentOff?: boolean
  goes?: boolean
  small?: boolean
  sites?: boolean
  covers?: boolean
  opened?: string
  placeholder?: string
}>()
const emit = defineEmits<{
  search: [q: string, one?: string]
  input: [q: string]
  pick: [provider: string, manga: Manga]
  open: [provider: string, id: string]
  covers: [provider: string, manga: Manga]
}>()
// bar: buttons after the search box; between: over the list; about, tools: a line's own;
// under: under the opened card, joined to it
defineSlots<{
  bar?(): unknown
  between?(): unknown
  about?(p: { provider: Provider }): unknown
  tools?(p: { provider: Provider }): unknown
  under?(): unknown
}>()

const { t } = useI18n()
const providers = useProviders()
const picks = useSearchPicks()
const picksKey = props.page
  ? searchPicksKey
  : picks.copy(props.sites ? 'mangal.search.sites' : searchPicksKey)
const isPicked = (key: string) =>
  Array.isArray(props.picked) ? props.picked.includes(key) : props.picked === key
const loadError = ref('')
const input = ref(props.one ? '' : (props.query ?? ''))
watch(input, (q) => emit('input', q))
// a dialog's searches share their text
watch(
  () => props.query,
  (q) => props.page || (input.value = q ?? '')
)
const { results, search, searchOne, clear, stop } = useMultiSearch(
  props.sites ? searchSite : undefined
)
// the next page's code waits for the connections its searches hold
if (props.page) onBeforeRouteLeave(stop)
const sources = props.sites ? useMetadataSources() : undefined
const listed = computed<Provider[]>(() =>
  sources
    ? sources.value
        .filter((s) => s.enabled)
        .map((s) => ({ id: s.code, name: s.name, version: '', disabled: false }))
    : providers.enabled.filter(
        (p) => p.id !== props.exclude && (!props.only || p.id === props.only)
      )
)
const isOn = (id: string) => !!props.only || picks.isOn(picksKey, id)
const asked = computed(() => listed.value.filter((p) => isOn(p.id)))
const toggle = (id: string) =>
  picks.toggle(
    picksKey,
    id,
    (props.sites ? listed.value : providers.list).map((p) => p.id)
  )

// a provider's own search, in its line: its 🔍 grows into it, focused, and it folds back a
// while after the focus left it; one at a time
const ownOpen = ref('')
const queries = reactive<Record<string, string>>({})
const OWN_IDLE = 6000
let idle: ReturnType<typeof setTimeout> | undefined
function leftOwn(e: FocusEvent, id: string) {
  const box = e.currentTarget as HTMLElement
  clearTimeout(idle)
  // another window leaves the focus where it was
  idle = setTimeout(() => {
    if (ownOpen.value === id && !box.contains(document.activeElement)) ownOpen.value = ''
  }, OWN_IDLE)
}
const backOwn = () => clearTimeout(idle)
onBeforeUnmount(backOwn)
function openOwn(id: string) {
  clearTimeout(idle)
  ownOpen.value = id
  queries[id] ||= input.value
  focusOwn(id)
}
// Escape: only its search closes, not the dialog it's in (nor over its open recent list)
function closeOwn(e: KeyboardEvent) {
  if (e.defaultPrevented) return
  e.preventDefault()
  e.stopPropagation()
  ownOpen.value = ''
}
function focusOwn(id: string) {
  void nextTick(() =>
    document.querySelector<HTMLInputElement>(`[data-test="search-${id}"] input`)?.focus()
  )
}

// the order: what's found (or to be asked), the ones with nothing, the ones that failed, each in
// the providers' own order; then those left out of the search, folded. One switched off keeps
// its results until the next search
const leftOut = (id: string) => !isOn(id) && !results.value[id]
const rank = (id: string) => {
  const r = results.value[id]
  return leftOut(id) ? 3 : !r || r.loading ? 0 : r.error ? 2 : r.mangas.length ? 0 : 1
}
const showLeftOut = ref(false)
const ordered = computed(() =>
  listed.value.map((p) => ({ p, rank: rank(p.id) })).sort((a, b) => a.rank - b.rank)
)
const leftOutCount = computed(() => ordered.value.filter((o) => o.rank === 3).length)
// null: the left out ones' own line
const lines = computed<(Provider | null)[]>(() => [
  ...ordered.value.filter((o) => o.rank < 3).map((o) => o.p),
  ...(leftOutCount.value ? [null] : []),
  ...(showLeftOut.value ? ordered.value.filter((o) => o.rank === 3).map((o) => o.p) : [])
])
// the errors shown whole
const errorsOpen = reactive(new Set<string>())

// the lines folded, and those showing everything they found
const folded = reactive(new Set<string>())
const whole = reactive(new Set<string>())
const flip = (set: Set<string>, id: string) => void (set.delete(id) || set.add(id))

let last = ''
function submit(q: string, one?: string) {
  last = `${one ?? ''}/${q}`
  if (one) {
    folded.delete(one)
    whole.delete(one)
    void searchOne(one, q)
  } else {
    folded.clear()
    whole.clear()
    // alone in its dialog, everything it found shows
    if (props.only) whole.add(props.only)
    search(asked.value, q)
  }
  emit('search', q, one)
}
// the query the props ask for
function follow() {
  const q = props.query?.trim() ?? ''
  if (`${props.one ?? ''}/${q}` === last) return
  loadError.value = ''
  if (!q) {
    last = ''
    input.value = ''
    clear()
    // a link to a provider: its line, ready to search
    if (props.one && listed.value.some((p) => p.id === props.one)) {
      last = `${props.one}/`
      ownOpen.value = props.one
      focusOwn(props.one)
    }
  } else if (!props.one) {
    input.value = q
    submit(q)
  } else if (listed.value.some((p) => p.id === props.one)) {
    ownOpen.value = props.one
    queries[props.one] = q
    submit(q, props.one)
  } else if (!providers.isDisabled(props.one))
    loadError.value = t('search.not_installed', { provider: props.one })
}

onMounted(async () => {
  if (props.sites) {
    try {
      await loadMetadataSources()
    } catch (e) {
      loadError.value = errorMessage(e)
    }
    return
  }
  await providers.load()
  if (providers.error) loadError.value = providers.error
  else if (props.only && !listed.value.length)
    loadError.value = t('search.not_installed', { provider: props.only })
  else if (props.page || props.only) follow()
  if (props.page) watch(() => [props.query, props.one, listed.value.length], follow)
})

// one row while it fits (8 cards), then two rows, the rest further right
const stripColumns = (n: number) => Math.max(Math.ceil(n / 2), Math.min(n, 8))
</script>

<template>
  <SearchBar
    v-model="input"
    narrow
    :small="small"
    :class="{ 'mb-2': small }"
    :disabled="!asked.length"
    :picks="only ? undefined : picksKey"
    :pick-ids="listed.map((p) => p.id)"
    :pick-sites="sites"
    :history="sites ? 'metadata' : 'mangas'"
    :placeholder="placeholder ?? (only ? undefined : t('providers.search_placeholder'))"
    @submit="submit"
  >
    <slot name="bar" />
  </SearchBar>
  <slot name="between" />
  <LoadState :error="loadError" />
  <TransitionGroup v-if="listed.length" tag="div" name="lines" class="card provider-list mb-3">
    <template v-for="p in lines" :key="p?.id ?? ''">
      <button
        v-if="!p"
        type="button"
        class="provider-row left-out"
        :aria-expanded="showLeftOut"
        data-test="left-out"
        @click="showLeftOut = !showLeftOut"
      >
        <i class="bi small me-1" :class="showLeftOut ? 'bi-chevron-down' : 'bi-chevron-right'" />{{
          t('search.left_out')
        }}
        <span class="badge text-bg-secondary">{{ leftOutCount }}</span>
      </button>
      <div
        v-else
        class="provider-row"
        :data-provider="p.id"
        :class="{ 'provider-dim': !isOn(p.id) }"
        data-test="provider"
      >
        <div class="provider-line">
          <span
            class="provider-name text-truncate"
            :title="sites ? p.name : `${p.name} ${p.version ?? ''} · ${p.id}`"
            ><SiteIcon v-bind="sites ? { source: p.id } : { provider: p.id }" class="me-1" /><span
              class="fw-semibold"
              >{{ p.name }}</span
            >
            <small v-if="page" class="text-secondary ms-1">{{ p.version }}</small></span
          >
          <slot name="about" :provider="p"><span class="provider-about" /></slot>
          <template v-if="results[p.id]">
            <LoadingBadge v-if="results[p.id]!.loading" :text="t('search.searching')" />
            <template v-else-if="results[p.id]!.mangas.length">
              <button
                v-if="!only && !folded.has(p.id)"
                type="button"
                class="btn btn-sm btn-outline-secondary py-0 text-nowrap"
                :data-test="`whole-${p.id}`"
                @click="flip(whole, p.id)"
              >
                {{ whole.has(p.id) ? t('search.show_less') : t('search.show_all') }}
              </button>
              <button
                type="button"
                class="badge text-bg-secondary border-0"
                :aria-expanded="!folded.has(p.id)"
                :title="t(folded.has(p.id) ? 'search.unfold' : 'search.fold')"
                :data-test="`fold-${p.id}`"
                @click="flip(folded, p.id)"
              >
                {{ results[p.id]!.mangas.length
                }}<i
                  class="bi"
                  :class="folded.has(p.id) ? 'bi-chevron-right' : 'bi-chevron-down'"
                />
              </button>
            </template>
            <span
              v-else-if="!results[p.id]!.error"
              class="badge text-bg-warning"
              data-test="multi-none"
              >{{ t('search.none') }}</span
            >
          </template>
          <template v-if="!only">
            <!-- the button grows to the left into the search, its right edge stays -->
            <div
              class="own-search"
              :class="{ open: ownOpen === p.id }"
              @keydown.esc="ownOpen === p.id && closeOwn($event)"
              @focusin="backOwn"
              @focusout="leftOwn($event, p.id)"
            >
              <SearchBar
                v-if="ownOpen === p.id"
                v-model="queries[p.id]"
                small
                class="own-bar flex-nowrap"
                :history="sites ? 'metadata' : 'mangas'"
                :placeholder="t('providers.search_one', { name: p.name })"
                :data-test="`search-${p.id}`"
                @submit="(q) => submit(q, p.id)"
              >
                <button
                  v-if="page"
                  class="btn btn-sm btn-outline-secondary text-nowrap"
                  type="button"
                  :disabled="!queries[p.id]?.trim()"
                  :title="t('search.by_id_tip')"
                  data-test="open-id"
                  @click="emit('open', p.id, queries[p.id]!.trim())"
                >
                  {{ t('search.by_id') }}
                </button>
              </SearchBar>
              <button
                v-else
                type="button"
                class="btn btn-sm btn-outline-secondary py-0"
                :aria-label="t('providers.search_one', { name: p.name })"
                :title="t('providers.search_one', { name: p.name })"
                :data-test="`open-search-${p.id}`"
                @click="openOwn(p.id)"
              >
                <i class="bi bi-search" />
              </button>
            </div>
            <div
              class="form-check form-switch mb-0 text-nowrap"
              :title="
                page
                  ? t(isOn(p.id) ? 'providers.searched_tip' : 'providers.left_out_tip')
                  : t('search.asked_tip')
              "
            >
              <input
                :id="`searched-${picksKey}-${p.id}`"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :checked="isOn(p.id)"
                :data-test="`searched-${p.id}`"
                @change="toggle(p.id)"
              />
              <label
                class="form-check-label small text-secondary"
                :for="`searched-${picksKey}-${p.id}`"
                >{{ page ? t('providers.in_multi_search') : t('search.asked') }}</label
              >
            </div>
          </template>
          <slot name="tools" :provider="p" />
        </div>
        <div v-if="results[p.id]?.error" class="small text-danger mt-1" data-test="multi-error">
          <div class="d-flex align-items-center gap-2">
            <button
              type="button"
              class="error-line text-truncate"
              :aria-expanded="errorsOpen.has(p.id)"
              :title="t(errorsOpen.has(p.id) ? 'search.failed.less' : 'search.failed.more')"
              :data-test="`error-${p.id}`"
              @click="flip(errorsOpen, p.id)"
            >
              <i
                class="bi me-1"
                :class="errorsOpen.has(p.id) ? 'bi-chevron-down' : 'bi-chevron-right'"
              />{{ results[p.id]!.line }}
            </button>
            <CopyButton :text="results[p.id]!.error" :label="t('search.failed.copy')" />
          </div>
          <UnfoldBox :open="errorsOpen.has(p.id)"
            ><div class="error-whole font-monospace mt-1" data-test="error-whole">
              {{ results[p.id]!.error }}
            </div></UnfoldBox
          >
        </div>
        <!-- slides open when they arrive; a new search's take the place of the ones before -->
        <Transition name="unfold">
          <div v-if="results[p.id]?.mangas.length && !folded.has(p.id)" class="unfold">
            <div class="unfold-clip">
              <div
                class="results py-2"
                :class="{ whole: whole.has(p.id), stale: results[p.id]!.loading }"
                :style="{ '--columns': stripColumns(results[p.id]!.mangas.length) }"
                data-test="multi-section"
              >
                <template v-for="m in results[p.id]!.mangas" :key="m.id">
                  <MangaCard
                    :manga="m"
                    :class="{ 'card-opened': opened === `${p.id}/${m.id}` }"
                    :picked="isPicked(`${p.id}/${m.id}`)"
                    :current="current === `${p.id}/${m.id}`"
                    :off="currentOff && current === `${p.id}/${m.id}`"
                    :goes="goes"
                    :page="
                      goes || sites
                        ? undefined
                        : { name: 'provider-manga', params: { provider: p.id, manga: m.id } }
                    "
                    :covers="covers && p.traits?.covers"
                    :covers-open="opened === `${p.id}/${m.id}`"
                    data-test="multi-result"
                    @covers="emit('covers', p.id, m)"
                    @click="(currentOff && current === `${p.id}/${m.id}`) || emit('pick', p.id, m)"
                  />
                  <div v-if="opened === `${p.id}/${m.id}`" class="under"><slot name="under" /></div>
                </template>
              </div>
            </div>
          </div>
        </Transition>
      </div>
    </template>
  </TransitionGroup>
</template>

<style scoped>
.lines-move {
  transition: transform 0.3s ease;
}
.lines-enter-active {
  animation: fade-in 0.2s ease;
}
.left-out {
  border-width: 0 0 1px;
  background: none;
  color: inherit;
  text-align: start;
  font-weight: 600;
}
.own-search {
  display: flex;
  justify-content: flex-end;
  flex: 0 0 2rem;
  min-width: 0;
  overflow: clip;
  transition: flex-basis 0.25s ease;
}
/* once grown it isn't clipped: its recent searches hang under it */
.own-search.open {
  flex: 0 1 22rem;
  overflow: visible;
  animation: own-grow 0.25s;
  /* taller than the line, which doesn't grow for it */
  margin-block: -0.25rem;
}
/* never narrower than its buttons: wrapped, they made the line tall for a moment and the lines
   under it flew */
.own-bar {
  flex: 0 0 auto;
  width: max(100%, 14rem);
}
.own-bar :deep(.input-group) {
  flex-wrap: nowrap;
}
/* its recent searches once it's grown */
.own-bar :deep(.recent) {
  animation: fade-in 0.15s 0.25s backwards;
}
@keyframes own-grow {
  from,
  to {
    overflow: clip;
  }
}
@media (max-width: 767.98px) {
  .own-search.open {
    order: 8;
    flex-basis: 100%;
  }
}
.error-line {
  min-width: 0;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
}
.error-line:hover {
  text-decoration: underline;
}
.error-whole {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (prefers-reduced-motion: reduce) {
  .lines-move,
  .own-search {
    transition: none;
  }
}
/* at most two rows (stripColumns), scrolls sideways; whole: every one, down the page */
.results {
  display: grid;
  grid-template-columns: repeat(var(--columns), 9.5rem);
  gap: 0.5rem;
  overflow-x: auto;
  transition: opacity 0.25s ease;
  /* the cards after an opened one fill its row, over what it opened */
  grid-auto-flow: row dense;
  container-type: inline-size;
}
.results.stale {
  opacity: 0.5;
}
.results.whole {
  grid-template-columns: repeat(auto-fill, 9.5rem);
}
/* an opened card and what it opened are one shape: the same edge and fill, joined over the gap */
.card-opened,
.under {
  --opened-bg: color-mix(in srgb, var(--mg-accent) 14%, var(--bs-body-bg));
  border: 2px solid var(--mg-accent) !important;
  background: var(--opened-bg) !important;
}
.card-opened {
  border-bottom: 0 !important;
  border-bottom-left-radius: 0;
  border-bottom-right-radius: 0;
}
.card-opened::after {
  content: '';
  position: absolute;
  z-index: 1;
  top: 100%;
  left: -2px;
  right: -2px;
  height: calc(0.5rem + 2px);
  border: solid var(--mg-accent);
  border-width: 0 2px;
  background: var(--opened-bg);
}
/* as wide as what's seen of the strip, wherever it's scrolled to */
.under {
  grid-column: 1 / -1;
  justify-self: start;
  position: sticky;
  left: 0;
  width: 100cqi;
  padding: 0.5rem;
  border-radius: var(--bs-border-radius);
}
</style>
