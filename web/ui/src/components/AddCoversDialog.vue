<script setup lang="ts">
import { between } from '@/composables/useSelection'
import { computed, nextTick, reactive, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { CoverFetch, LibraryCover, Manga, ProviderMangaCover } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import LoadingBadge from '@/components/LoadingBadge.vue'
import MangaCard from '@/components/MangaCard.vue'
import ModalShell from '@/components/ModalShell.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import ViewSwitch from '@/components/ViewSwitch.vue'
import { sourceNames } from '@/composables/format'
import { useAction } from '@/composables/useAction'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'

// covers for the library manga: every new one of its own sources at once, or picked ones of
// any metadata site or provider (a tab each, one search text and one selection for both). A
// card toggles; a provider that lists a manga's covers (MangaDex's volumes) shows them under
// its card. The manga isn't linked to what's picked.
const props = defineProps<{ manga: number; title: string }>()
// added: kept in the manga's covers; use: the only one, to make its cover (the caller plans it)
const emit = defineEmits<{
  close: []
  fetched: [r: CoverFetch]
  added: []
  use: [cover: LibraryCover]
}>()
const { t } = useI18n()
const action = useAction()
const providers = useProviders()
const st = useStatus()
const toasts = useToasts()

async function fetchOwn() {
  const r = await action.run(
    () =>
      ok(
        client.POST('/v1/library/mangas/{id}/covers/fetch', {
          params: { path: { id: props.manga } }
        })
      ),
    (r) => (r.added?.length ? t('covers.new_n', r.added.length) : t('covers.none_new'))
  )
  if (r) emit('fetched', r)
}

const query = ref(props.title)
const tab = ref('sites')

interface Pick {
  source: string
  site: boolean
  id: string
  // the search that finds the manga again
  query: string
  title: string
  src: string
  // one of the covers its provider lists, else the manga's own
  cover?: string
}
const picks = reactive(new Map<string, Pick>())
const sizes = reactive(new Map<string, string>())
const failed = reactive(new Set<string>())
const pickedIn = (site: boolean) => [...picks.values()].filter((p) => p.site === site).length
const mangaKeys = computed(() => [...picks.keys()])
const tabs = computed(() =>
  (['sites', 'providers'] as const).map((value) => {
    const n = pickedIn(value === 'sites')
    return { value, label: t(`covers.add.${value}`) + (n ? ` (${n})` : '') }
  })
)
function toggle(key: string, p: Pick) {
  if (!picks.delete(key) && p.src) picks.set(key, p)
}
const toggleManga = (site: boolean, source: string, m: Manga) =>
  toggle(`${source}/${m.id}`, {
    source,
    site,
    id: m.id,
    query: m.title,
    title: m.title,
    src: imageURL(m.cover, m.url)
  })
const where = (p: Pick) => (p.site ? (sourceNames[p.source] ?? p.source) : providers.name(p.source))
function loaded(key: string, e: Event) {
  const i = e.target as HTMLImageElement
  sizes.set(key, `${i.naturalWidth}×${i.naturalHeight}`)
}

// the covers a provider lists for one of its mangas, one manga's at a time
const volumes = ref<{
  provider: string
  manga: Manga
  covers?: ProviderMangaCover[]
  error?: string
  locale: string
}>()
const opened = computed(
  () => volumes.value && `${volumes.value.provider}/${volumes.value.manga.id}`
)
const volumesBox = useTemplateRef<HTMLElement>('volumesBox')
async function showVolumes(provider: string, manga: Manga) {
  if (opened.value === `${provider}/${manga.id}`) return void (volumes.value = undefined)
  volumes.value = { provider, manga, locale: '' }
  const v = volumes.value
  try {
    v.covers = await ok(
      client.GET('/v1/providers/{provider}/manga/covers', {
        params: { path: { provider }, query: { manga_id: manga.id } }
      })
    )
  } catch (e) {
    v.error = errorMessage(e)
  }
  await nextTick()
  volumesBox.value?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' })
}
const locales = computed(() =>
  [...new Set((volumes.value?.covers ?? []).map((c) => c.locale ?? ''))].filter(Boolean).sort()
)
const shown = computed(() =>
  (volumes.value?.covers ?? []).filter(
    (c) => !volumes.value!.locale || c.locale === volumes.value!.locale
  )
)
const volumeKey = (c: ProviderMangaCover) => `${opened.value}#${c.url}`
const volumeName = (c: ProviderMangaCover) =>
  (c.volume ? t('covers.add.volume', { n: c.volume }) : t('covers.add.no_volume')) +
  (c.locale ? ` · ${c.locale}` : '')
function toggleVolume(c: ProviderMangaCover) {
  const { provider, manga } = volumes.value!
  toggle(volumeKey(c), {
    source: provider,
    site: false,
    id: manga.id,
    query: manga.title,
    title: `${manga.title} · ${volumeName(c)}`,
    src: imageURL(c.url, manga.url),
    cover: c.url
  })
}
// shift: every one since the last clicked, as it is
let last: string | undefined
function pickVolume(c: ProviderMangaCover, e: MouseEvent) {
  const list = e.shiftKey && last ? between(shown.value, volumeKey, last, volumeKey(c)) : []
  if (!list.length) {
    last = volumeKey(c)
    return toggleVolume(c)
  }
  const on = picks.has(last!)
  list.forEach((x) => picks.has(volumeKey(x)) !== on && toggleVolume(x))
}
const allShown = computed(() => shown.value.every((c) => picks.has(volumeKey(c))))
function toggleShown() {
  const all = allShown.value
  shown.value.forEach((c) => picks.has(volumeKey(c)) === all && toggleVolume(c))
}

// a request per manga, a big selection of its volumes in several, so it shows how far it is
const CHUNK = 10
const adding = ref(0)
async function add(use: boolean) {
  const groups: [string, Pick][][] = []
  for (const e of picks) {
    const p = e[1]
    const g = groups.find(
      (g) =>
        p.cover &&
        g[0]![1].cover &&
        g[0]![1].source === p.source &&
        g[0]![1].id === p.id &&
        g.length < CHUNK
    )
    if (g) g.push(e)
    else groups.push([e])
  }
  const total = picks.size
  const added: LibraryCover[] = []
  const warnings: string[] = []
  for (const g of groups) {
    adding.value = Math.min(total, total - picks.size + g.length)
    const { source, id, query } = g[0]![1]
    const r = await action.run(() =>
      ok(
        client.POST('/v1/library/mangas/{id}/covers/from', {
          params: { path: { id: props.manga } },
          body: { source, id, query, covers: g.flatMap(([, p]) => p.cover ?? []) }
        })
      )
    )
    // the failed ones stay selected (their error is a toast)
    if (!r) continue
    const missed = r.failed ?? []
    added.push(...(r.added ?? []))
    warnings.push(...(r.warnings ?? []))
    g.forEach(([key, p]) => missed.includes(p.cover ?? '') || picks.delete(key))
  }
  adding.value = 0
  if (warnings.length) toasts.push('danger', warnings.join('\n'), 8000)
  if (!added.length) return
  if (use) return emit('use', added[0]!)
  toasts.push('success', t('covers.add.added_n', added.length))
  emit('added')
  if (!picks.size) emit('close')
}
const busy = computed(() => action.busy.value || !!adding.value)
</script>

<template>
  <ModalShell
    open
    :title="t('covers.add.title', { title })"
    size="large"
    tall
    :busy="busy"
    data-test="add-covers-dialog"
    @close="emit('close')"
  >
    <div
      v-if="st.allows('POST /v1/library/mangas/{id}/covers/fetch')"
      class="card provider-list mb-3"
    >
      <div class="provider-row provider-line">
        <div class="me-auto min-w-0">
          <span class="fw-semibold me-2">{{ t('covers.add.own') }}</span
          ><span class="small text-secondary">{{ t('covers.add.own_help') }}</span>
        </div>
        <button
          type="button"
          class="btn btn-sm btn-outline-primary text-nowrap"
          :title="t('covers.add.own_tip')"
          :disabled="busy"
          data-test="fetch-covers"
          @click="fetchOwn"
        >
          <i class="bi bi-arrow-repeat me-1" />{{ t('covers.add.own_get') }}
        </button>
      </div>
    </div>
    <div class="d-flex flex-wrap align-items-center column-gap-2">
      <ViewSwitch v-model="tab" class="mb-2" :options="tabs" />
      <div v-show="tab === 'sites'" class="tab-body" data-test="covers-sites">
        <MultiSearch
          sites
          small
          :query="query"
          :picked="mangaKeys"
          :placeholder="t('covers.add.sites_placeholder')"
          @input="query = $event"
          @pick="(s, m) => toggleManga(true, s, m)"
        />
      </div>
      <div v-show="tab === 'providers'" class="tab-body" data-test="covers-providers">
        <MultiSearch
          small
          covers
          :query="query"
          :picked="mangaKeys"
          :opened="opened"
          @input="query = $event"
          @search="(_, one) => (!one || one === volumes?.provider) && (volumes = undefined)"
          @pick="(p, m) => toggleManga(false, p, m)"
          @covers="showVolumes"
        >
          <template #under>
            <div v-if="volumes" ref="volumesBox" class="volumes-box" data-test="volumes">
              <div class="d-flex flex-wrap align-items-center gap-2 small">
                <span class="fw-semibold text-truncate">{{
                  t('covers.add.volumes_of', { title: volumes.manga.title })
                }}</span>
                <LoadingBadge
                  v-if="!volumes.covers && !volumes.error"
                  :text="t('search.searching')"
                />
                <template v-else-if="volumes.covers">
                  <span class="badge text-bg-secondary">{{ shown.length }}</span>
                  <select
                    v-if="locales.length > 1"
                    v-model="volumes.locale"
                    class="form-select form-select-sm w-auto"
                    :aria-label="t('covers.add.language')"
                    data-test="volumes-locale"
                  >
                    <option value="">{{ t('covers.add.every_language') }}</option>
                    <option v-for="l in locales" :key="l" :value="l">{{ l }}</option>
                  </select>
                  <button
                    v-if="shown.length"
                    type="button"
                    class="btn btn-sm btn-outline-secondary py-0"
                    data-test="volumes-all"
                    @click="toggleShown"
                  >
                    {{ t(allShown ? 'covers.add.unselect_all' : 'covers.add.select_all') }}
                  </button>
                </template>
                <button
                  type="button"
                  class="btn-close btn-sm ms-auto"
                  :aria-label="t('covers.add.close_volumes')"
                  :title="t('covers.add.close_volumes')"
                  @click="volumes = undefined"
                />
              </div>
              <div v-if="volumes.error" class="small text-danger mt-1">{{ volumes.error }}</div>
              <div v-else-if="volumes.covers && !shown.length" class="small text-secondary mt-1">
                {{ t('search.nothing_found') }}
              </div>
              <div v-else class="volumes pt-2">
                <MangaCard
                  v-for="c in shown"
                  :key="c.url"
                  :manga="{
                    id: c.locale ?? '',
                    title: volumeName(c),
                    cover: c.thumbnail || c.url,
                    url: volumes.manga.url
                  }"
                  :picked="picks.has(volumeKey(c))"
                  data-test="volume-cover"
                  @mousedown.shift.prevent
                  @click="pickVolume(c, $event)"
                />
              </div>
            </div>
          </template>
        </MultiSearch>
      </div>
    </div>
    <template #footer>
      <div class="d-flex flex-wrap align-items-center gap-2 w-100">
        <span v-if="!picks.size" class="small text-secondary me-auto">{{
          t('covers.add.none_picked')
        }}</span>
        <div v-else class="picks me-auto" data-test="picked-covers">
          <button
            v-for="[key, p] in picks"
            :key="key"
            type="button"
            class="pick btn btn-sm p-1"
            :title="`${t('covers.add.remove')}: ${where(p)} · ${p.title}`"
            :aria-label="`${t('covers.add.remove')}: ${where(p)} · ${p.title}`"
            :disabled="busy"
            data-test="picked-cover"
            @click="picks.delete(key)"
          >
            <img
              v-if="!failed.has(key)"
              :src="p.src"
              alt=""
              @load="loaded(key, $event)"
              @error="failed.add(key)"
            />
            <i v-else class="bi bi-image" />
            <span class="d-block text-secondary">{{
              failed.has(key) ? t('covers.add.no_image') : (sizes.get(key) ?? '…')
            }}</span>
          </button>
        </div>
        <template v-if="picks.size">
          <button
            type="button"
            class="btn btn-outline-secondary text-nowrap"
            :disabled="busy"
            data-test="clear-covers"
            @click="picks.clear()"
          >
            {{ t('covers.add.clear') }}
          </button>
          <button
            v-if="picks.size === 1 && st.allows('POST /v1/library/mangas/{id}/covers/use')"
            type="button"
            class="btn btn-outline-primary text-nowrap"
            :title="t('covers.add.use_tip')"
            :disabled="busy"
            data-test="use-found-cover"
            @click="add(true)"
          >
            {{ t('covers.add.use') }}
          </button>
          <button
            type="button"
            class="btn btn-primary text-nowrap"
            :title="t('covers.add.add_tip')"
            :disabled="busy"
            data-test="add-covers"
            @click="add(false)"
          >
            {{ adding ? t('covers.add.adding', { n: adding }) : t('covers.add.add_n', picks.size) }}
          </button>
        </template>
      </div>
    </template>
  </ModalShell>
</template>

<style scoped>
/* its search bar sits beside the tabs, the rest under them */
.tab-body {
  display: contents;
}
.tab-body > :deep(*) {
  flex: 0 0 100%;
  min-width: 0;
}
.tab-body > :deep(:first-child) {
  flex: 1 1 20rem;
}
.volumes-box {
  scroll-margin: 0.75rem;
}
.volumes {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(7.5rem, 1fr));
  gap: 0.5rem;
  max-height: 22rem;
  overflow-y: auto;
}
.picks {
  display: flex;
  gap: 0.25rem;
  min-width: 0;
  max-width: 100%;
  flex: 1 1 12rem;
  overflow-x: auto;
}
.pick {
  flex: none;
  font-size: 0.7rem;
  line-height: 1.2;
}
.pick > img {
  height: 3.5rem;
  border-radius: 0.2rem;
}
</style>
