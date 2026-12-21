<script setup lang="ts">
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import ReadMark from '@/components/ReadMark.vue'
import { useSelection } from '@/composables/useSelection'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { errorMessage, mangaGone } from '@/api/errors'
import { imageURL } from '@/api/urls'
import type { ProviderChapter } from '@/api/schemas'
import FillDialog from '@/components/FillDialog.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import { useDownloadProcessing } from '@/composables/downloadProcessing'
import AddToLibraryDialog from '@/components/AddToLibraryDialog.vue'
import MangaHeader from '@/components/MangaHeader.vue'
import DropMenu from '@/components/DropMenu.vue'
import WatchItem from '@/components/WatchItem.vue'
import MetaIDs, { defaultWhy } from '@/components/MetaIDs.vue'
import { libraryBadges } from '@/composables/libraryLinks'
import MenuHead from '@/components/MenuHead.vue'
import FolderBadge from '@/components/FolderBadge.vue'
import ReadNextButton from '@/components/ReadNextButton.vue'
import SelectionBar from '@/components/SelectionBar.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import SettingLink from '@/components/SettingLink.vue'
import BindMenu from '@/components/BindMenu.vue'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import SortTh from '@/components/SortTh.vue'
import ColumnCells from '@/components/ColumnCells.vue'
import ColumnsMenu from '@/components/ColumnsMenu.vue'
import { useColumns } from '@/composables/useColumns'
import { providerChapterColumns } from '@/composables/chapterColumns'
import TrackingPanel from '@/components/TrackingPanel.vue'
import { usePager } from '@/composables/usePager'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { usePinned } from '@/composables/usePinned'
import { useTable, type Table } from '@/composables/useTable'
import { num, size } from '@/composables/format'
import { chapter, markReads, marked, numbers } from '@/composables/markReads'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import RefreshDataButton from '@/components/RefreshDataButton.vue'
import ProviderDisabled from '@/components/ProviderDisabled.vue'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const provider = computed(() => String(route.params.provider))
const mangaID = computed(() => String(route.params.manga))
const providers = useProviders()
const changes = useChanges()
const jobs = useJobs()
const metaIDs = ref<InstanceType<typeof MetaIDs>>()
// the chapters' row pins under the tabs once it reaches them, the table's header under it
const tabRow = ref<HTMLElement>()
usePinned(tabRow, '--bar-h')
const action = useAction()
const st = useStatus()

// gone: the provider doesn't have the manga (any more), said as such; another error of the
// provider is said with its reason
const gone = ref(false)
const pm = useLoad(async () => {
  gone.value = false
  try {
    return await ok(
      client.GET('/v1/providers/{provider}/manga', {
        params: { path: { provider: provider.value }, query: { manga_id: mangaID.value } }
      })
    )
  } catch (e) {
    gone.value = mangaGone(e)
    throw new Error(
      gone.value
        ? errorMessage(e)
        : t('provider_manga.get_failed', { provider: provider.value, error: errorMessage(e) })
    )
  }
}, [provider, mangaID, () => changes.version])
const chapters = useLoad(
  () =>
    ok(
      client.GET('/v1/providers/{provider}/chapters', {
        params: { path: { provider: provider.value }, query: { manga_id: mangaID.value } }
      })
    ),
  [provider, mangaID, () => jobs.finished]
)
const info = useLoad(
  () =>
    ok(client.GET('/v1/providers/{provider}', { params: { path: { provider: provider.value } } })),
  [provider]
)
const providerName = computed(() => info.data.value?.name ?? provider.value)
// opened from a search or a library manga: their trail, and back to them
crumbs(
  () => [
    { title: t('provider_manga.crumb'), to: { name: 'providers' } },
    { title: providerName.value, to: { name: 'search', params: { provider: provider.value } } },
    { title: pm.data.value?.manga.title ?? mangaID.value }
  ],
  { search: 1, 'multi-search': 1, 'library-manga': 2 }
)

const key = (c: ProviderChapter) => `${c.volume}/${c.number}`
// the shown order and filters, in the query with a prefix; marks and downloads go by chapter
// number whatever the order
const table: Table<ProviderChapter> = useTable(
  computed(() => chapters.data.value),
  {
    number: { sort: (c) => c.number },
    title: { sort: (c) => c.title },
    volume: { sort: (c) => c.volume, filter: (c) => (c.volume ? num(c.volume) : '') },
    downloaded: {
      sort: (c) => !!c.downloaded,
      filter: (c) => (c.downloaded ? 'downloaded' : 'not downloaded')
    },
    size: { sort: (c) => c.size },
    read: { sort: (c) => c.reads, filter: (c) => (c.reads ? 'read' : 'unread') }
  },
  'ch.',
  false,
  'number'
)
const pager = usePager(table.rows, 100)
// the columns as the user set them, as the library manga's chapters
const columns = useColumns('provider-chapters', providerChapterColumns())
const sel = useSelection(table.rows, key, (c) => !c.unavailable)
const selected = sel.selected
// continue: the first chapter above the highest read (the server's), none when all are read
const next = computed(() => chapters.data.value?.find((c) => c.next))
// next is the first chapter: nothing to continue
const starting = computed(
  () => !!next.value && !chapters.data.value?.some((c) => c.number < next.value!.number)
)

// read marks: of the selected chapters, a row's, or up to a row's ("-12")
const canMark = computed(() => st.allows('POST /v1/history/mark'))
const canSelect = computed(() => canMark.value || st.allows('POST /v1/downloads'))
const trackingKey = ref(0)
// in the library: its links are the library manga's (the same badges as its page, changed
// there too); outside it, this manga's own bindings
const libDetail = useLoad(() => {
  const lib = pm.data.value?.library
  return lib
    ? ok(client.GET('/v1/library/mangas/{id}', { params: { path: { id: lib } } }))
    : Promise.resolve(undefined)
}, [() => pm.data.value?.library, () => changes.version])
const badges = computed(() => {
  const d = pm.data.value
  if (!d) return []
  const lib = libDetail.data.value
  if (d.library && lib) return libraryBadges(lib.bindings, lib.manga.metadata_ids, providers.name)
  return d.bindings.map((b) => ({
    source: b.source,
    id: b.id,
    default: b.default,
    primary: b.primary,
    why: b.default ? defaultWhy(!!b.primary) : undefined,
    origin: b.origin,
    score: b.score,
    approved: b.approved
  }))
})
const inLibrary = computed(() => !!pm.data.value?.library && !!libDetail.data.value)
async function markChapters(which: string, unread = false) {
  if (
    await action.run(
      () => markReads({ provider: provider.value, manga_id: mangaID.value }, which, unread),
      (r) => marked(r, unread)
    )
  ) {
    sel.clear()
    chapters.load()
    trackingKey.value++
  }
}
const markSelected = (unread: boolean) =>
  markChapters(
    numbers(
      (chapters.data.value ?? [])
        .filter((c) => selected.value.has(key(c)))
        .map((c) => chapter(c.volume, c.number))
    ),
    unread
  )

// selectMissing skips the unavailable chapters, saying how many when there are any.
function selectMissing() {
  const missing = table.rows.value.filter((c) => !c.downloaded)
  const available = missing.filter((c) => !c.unavailable)
  sel.set(available)
  const skipped = missing.length - available.length
  if (skipped)
    useToasts().push('info', t('provider_manga.selected_skipped', { n: available.length, skipped }))
}

// selectorRanges are the chapter selectors (from-to) of the runs of selected chapters, in
// the list's order: one download each.
function selectorRanges(): string[] {
  const list = chapters.data.value ?? []
  const ranges: string[] = []
  let start: ProviderChapter | undefined
  let last: ProviderChapter | undefined
  for (const c of list) {
    if (selected.value.has(key(c))) {
      start ??= c
      last = c
    } else if (start && last) {
      ranges.push(start === last ? num(start.number) : `${num(start.number)}-${num(last.number)}`)
      start = last = undefined
    }
  }
  if (start && last)
    ranges.push(start === last ? num(start.number) : `${num(start.number)}-${num(last.number)}`)
  return ranges
}

// what a download gets, named on the row's download button and the toast
const processing = useDownloadProcessing(() => ({
  provider: provider.value,
  mangaId: mangaID.value
}))
async function download(selectors: string[]) {
  for (const chapters of selectors) {
    await action.run(
      () =>
        ok(
          client.POST('/v1/downloads', {
            body: { provider: provider.value, manga_id: mangaID.value, chapters }
          })
        ),
      (j) => t('library.queued_processing', { title: j.title, processing: processing.label.value })
    )
  }
  sel.clear()
}

// add to library: before downloading (MANGA-123)
const addOpen = ref(false)

// fill: the unavailable chapters from another provider
const fillOpen = ref(false)
const hasUnavailable = computed(() => (chapters.data.value ?? []).some((c) => c.unavailable))
function read(c: ProviderChapter) {
  const lib = pm.data.value?.library
  if (c.downloaded && c.path && lib) {
    router.push({ name: 'read-library', params: { id: lib }, query: { path: c.path } })
    return
  }
  router.push({
    name: 'read-online',
    params: { provider: provider.value, manga: mangaID.value },
    query: { chapter: String(c.number), volume: String(c.volume) }
  })
}
</script>

<template>
  <div v-if="gone" class="alert alert-warning" data-test="manga-gone">
    {{ t('provider_manga.gone', { provider: providerName }) }}
    <div class="small text-secondary mt-1">{{ pm.error.value }}</div>
  </div>
  <ProviderDisabled
    v-else-if="providers.isDisabled(provider)"
    :provider="provider"
    @enabled="(pm.load(), chapters.load())"
  />
  <LoadState v-else :loading="pm.loading.value && !pm.data.value" :error="pm.error.value" />
  <template v-if="pm.data.value">
    <MangaHeader
      :title="pm.data.value.manga.title"
      :description="pm.data.value.info?.description"
      :genres="pm.data.value.info?.genres"
      :tags="pm.data.value.info?.tags"
      :cover="
        pm.data.value.manga.cover
          ? imageURL(pm.data.value.manga.cover, pm.data.value.manga.url)
          : undefined
      "
    >
      <template #actions>
        <ReadNextButton
          v-if="next"
          :chapter="next.number"
          :title="next.title"
          :start="starting"
          @click="read(next)"
        />
        <button
          v-if="!pm.data.value.library && st.allows('POST /v1/library')"
          class="btn btn-sm btn-primary"
          :title="t('provider_manga.add_tip')"
          data-test="add-to-library"
          @click="addOpen = true"
        >
          <i class="bi bi-plus-lg" /> {{ t('provider_manga.add') }}
        </button>
        <BindMenu v-if="st.allows('PUT /v1/bindings')" @pick="(s) => metaIDs?.bind(s)" />
      </template>
      <template #badges>
        <PublicationBadge
          v-if="pm.data.value.info?.status || pm.data.value.info?.year"
          :status="pm.data.value.info.status"
          :dates="pm.data.value.info.publication_run || pm.data.value.info.year"
          :from="pm.data.value.info.dates_from"
        />
        <DropMenu
          toggle-class="badge text-bg-secondary border-0"
          :title="t('provider_manga.live_tip')"
          data-test="live-source"
        >
          <template #toggle
            ><SiteIcon :provider="provider" />
            {{ t('provider_manga.live', { provider: providerName })
            }}<span class="live-dot" aria-hidden="true"
          /></template>
          <MenuHead
            :label="t('library.source.id', { provider: providerName })"
            :value="mangaID"
            :copy-label="t('library.source.copy_id')"
          />
          <a
            v-if="pm.data.value.manga.url || info.data.value?.preferred"
            class="dropdown-item"
            :href="pm.data.value.manga.url || info.data.value?.preferred"
            target="_blank"
            rel="noopener noreferrer"
            data-test="open-site"
            ><i class="bi bi-box-arrow-up-right me-2" />{{
              t('provider_manga.open_on', { provider: providerName })
            }}</a
          >
          <WatchItem
            :provider="provider"
            :manga-id="mangaID"
            :watch="pm.data.value.watch"
            :title="pm.data.value.manga.title"
            @changed="pm.load()"
          />
          <RefreshDataButton
            :provider="provider"
            :manga-id="mangaID"
            item
            @refreshed="(pm.load(), chapters.load())"
          />
        </DropMenu>
        <FolderBadge
          v-if="pm.data.value.library"
          :to="{ name: 'library-manga', params: { id: pm.data.value.library } }"
          >{{ t('provider_manga.in_library') }}</FolderBadge
        >
        <WatchBadge v-if="pm.data.value.watch" :id="pm.data.value.watch" />
        <MetaIDs
          ref="metaIDs"
          :ids="badges"
          :library="inLibrary ? pm.data.value.library : undefined"
          :folder="inLibrary ? libDetail.data.value?.manga.dir : undefined"
          :provider="inLibrary ? undefined : provider"
          :manga-id="inLibrary ? undefined : mangaID"
          :title="inLibrary ? libDetail.data.value?.manga.title : pm.data.value.manga.title"
          :scope="inLibrary ? 'library' : 'online'"
          unbound
        />
      </template>
      <!-- the ids come from the bindings: a new one reloads it -->
      <TrackingPanel
        v-if="st.allows('GET /v1/providers/{provider}/tracking')"
        :key="badges.map((b) => b.source + b.id).join() + trackingKey"
        :provider="provider"
        :manga-id="mangaID"
        :title="pm.data.value.manga.title"
        @marked="chapters.load()"
        @link="(s) => metaIDs?.bind(s)"
      />
    </MangaHeader>

    <div ref="tabRow" class="tool-row pinned-bar pin-wide flex-wrap mb-2" data-selection-row>
      <h5 class="mb-0">
        {{ t('provider_manga.chapters') }}
        <small v-if="chapters.data.value" class="text-secondary">{{
          chapters.data.value.length
        }}</small>
      </h5>
      <!-- the selection's actions right after the heading, the buttons stay on the right:
           ticking a row never moves the list -->
      <SelectionBar
        v-if="selected.size"
        :count="selected.size"
        :busy="action.busy.value"
        :marks="canMark"
        @mark="markSelected"
        @unselect="sel.clear()"
      >
        <button
          v-if="st.allows('POST /v1/downloads')"
          class="btn btn-sm btn-primary"
          :disabled="action.busy.value"
          data-test="download-selected"
          @click="download(selectorRanges())"
        >
          <i class="bi bi-download me-1" />{{ t('provider_manga.download') }}
        </button>
      </SelectionBar>
      <span class="me-auto" />
      <button
        v-if="hasUnavailable && st.allows('POST /v1/providers/{provider}/fill')"
        class="btn btn-sm btn-outline-primary"
        data-test="fill"
        @click="fillOpen = true"
      >
        {{ t('provider_manga.fill') }}
      </button>
      <DownloadProcessingBadge
        v-if="st.allows('POST /v1/downloads')"
        :provider="provider"
        :manga-id="mangaID"
        :title="pm.data.value.manga.title"
      />
      <button
        v-if="st.allows('POST /v1/downloads')"
        class="btn btn-sm btn-outline-secondary"
        @click="selectMissing"
      >
        {{ t('provider_manga.select_missing') }}
      </button>
    </div>
    <LoadState
      :loading="chapters.loading.value && !chapters.data.value"
      :error="chapters.error.value"
      :empty="chapters.data.value && !chapters.data.value.length"
      :empty-text="t('provider_manga.none')"
    >
      <SettingLink class="ms-1" setting="providers.filter.show_unavailable_chapters">{{
        t('provider_manga.show_unavailable')
      }}</SettingLink>
      <SettingLink
        v-if="provider.includes('mangadex')"
        class="ms-1"
        setting="providers.filter.show_retired_chapters"
        >{{ t('provider_manga.show_retired') }}</SettingLink
      >
    </LoadState>
    <table
      v-if="chapters.data.value?.length"
      class="table table-sm table-hover"
      data-test="provider-chapters"
    >
      <thead class="pinned-head pin-wide">
        <tr>
          <th class="col-select">
            <SelectAllCheckbox v-if="canSelect" :sel="sel" />
          </th>
          <SortTh
            v-for="col in columns.shown.value"
            :key="col.id"
            :t="table"
            :col="col.id"
            :columns="columns"
            :class="col.class"
          />
          <!-- the row tools: always there, last, with the columns button -->
          <th class="col-fit text-end" data-test="tools-head"><ColumnsMenu :cols="columns" /></th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="c in pager.items.value"
          :key="key(c)"
          :class="{ 'table-active': selected.has(key(c)), 'text-secondary': c.unavailable }"
        >
          <td>
            <input
              v-if="canSelect"
              class="form-check-input"
              type="checkbox"
              data-test="select-chapter"
              :checked="sel.has(c)"
              :disabled="!!c.unavailable"
              @change="sel.toggle(c)"
            />
          </td>
          <ColumnCells
            :cols="columns.shown.value"
            :cell-class="{ volume: 'small', size: 'small text-nowrap' }"
          >
            <template #number>{{ num(c.number) }}</template>
            <template #title>
              <span
                v-if="c.unavailable"
                data-test="unavailable"
                :title="t('library.chapters.unavailable_tip', { reason: c.unavailable })"
                >{{ c.title }} [{{ c.unavailable }}]</span
              >
              <a v-else href="#" class="text-decoration-none" @click.prevent="read(c)">{{
                c.title
              }}</a>
            </template>
            <template #volume>{{ c.volume ? num(c.volume) : '' }}</template>
            <template #downloaded
              ><i
                v-if="c.downloaded"
                class="bi bi-download text-success"
                :title="t('provider_manga.downloaded')"
            /></template>
            <template #size
              ><span data-test="chapter-size">{{ c.size ? size(c.size) : '' }}</span></template
            >
            <template #read><ReadMark :reads="c.reads" /></template>
          </ColumnCells>
          <td class="col-fit text-end" data-test="row-tools">
            <button
              v-if="!c.unavailable"
              class="btn btn-sm btn-link py-0"
              :title="
                c.downloaded
                  ? t('provider_manga.read_downloaded')
                  : t('library.chapters.read_online')
              "
              data-test="read-online"
              @click="read(c)"
            >
              <i class="bi bi-book" />
            </button>
            <button
              v-if="!c.downloaded && !c.unavailable && st.allows('POST /v1/downloads')"
              class="btn btn-sm btn-link py-0"
              :title="
                t('library.chapters.download_row', {
                  n: num(c.number),
                  processing: processing.label.value
                })
              "
              data-test="download-chapter"
              @click="download([num(c.number)])"
            >
              <i class="bi bi-download" />
            </button>
            <template v-if="canMark">
              <button
                class="btn btn-sm btn-link py-0"
                :title="
                  c.reads ? t('library.chapters.mark_unread') : t('library.chapters.mark_read')
                "
                data-test="mark-chapter"
                :disabled="action.busy.value"
                @click="markChapters(chapter(c.volume, c.number), !!c.reads)"
              >
                <i :class="c.reads ? 'bi bi-eye-slash' : 'bi bi-check2-circle'" />
              </button>
              <button
                class="btn btn-sm btn-link py-0"
                :title="t('library.chapters.mark_up_to', { n: num(c.number) })"
                data-test="mark-up-to"
                :disabled="action.busy.value"
                @click="markChapters(`-${chapter(c.volume, c.number)}`)"
              >
                <i class="bi bi-check2-all" />
              </button>
            </template>
          </td>
        </tr>
      </tbody>
    </table>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>

  <AddToLibraryDialog
    :open="addOpen"
    :provider="provider"
    :manga-id="mangaID"
    :title="pm.data.value?.manga.title ?? mangaID"
    @close="addOpen = false"
  />
  <FillDialog
    :open="fillOpen"
    :provider="provider"
    :manga-id="mangaID"
    :title="pm.data.value?.manga.title ?? mangaID"
    @close="fillOpen = false"
  />
</template>
