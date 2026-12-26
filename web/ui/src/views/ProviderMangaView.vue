<script setup lang="ts">
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import ReadMark from '@/components/ReadMark.vue'
import SelectBox from '@/components/SelectBox.vue'
import { useSelection } from '@/composables/useSelection'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { errorMessage, mangaGone } from '@/api/errors'
import { imageURL } from '@/api/urls'
import type { ProviderChapter } from '@/api/schemas'
import UnavailableBadge from '@/components/UnavailableBadge.vue'
import VersionFetchDialog from '@/components/VersionFetchDialog.vue'
import { byDownload, originalAgain, versionLabel } from '@/composables/versions'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import { leftOut } from '@/composables/leftOut'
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
import ListedAge from '@/components/ListedAge.vue'
import LoadState from '@/components/LoadState.vue'
import { vShortcut } from '@/composables/shortcuts'
import PagerNav from '@/components/PagerNav.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import SortTh from '@/components/SortTh.vue'
import ChapterNumber from '@/components/ChapterNumber.vue'
import ColumnCells from '@/components/ColumnCells.vue'
import ColumnsMenu from '@/components/ColumnsMenu.vue'
import { useColumns } from '@/composables/useColumns'
import { hasVolumes, providerChapterColumns, volumeOrder } from '@/composables/chapterColumns'
import TrackingPanel from '@/components/TrackingPanel.vue'
import { usePager } from '@/composables/usePager'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { usePinned } from '@/composables/usePinned'
import { useTable, type Table } from '@/composables/useTable'
import { num, size } from '@/composables/format'
import { chapter, markReads, marked, numbers } from '@/composables/markReads'
import { downloadChapters, useProviderChapters } from '@/composables/providerChapters'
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
const chapters = useProviderChapters(() => ({ provider: provider.value, manga_id: mangaID.value }))
watch(
  [provider, mangaID],
  () => {
    chapters.reset()
    void chapters.reload()
  },
  { immediate: true }
)
watch(() => jobs.finished, chapters.reload)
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
    { title: providerName.value, to: { name: 'providers', query: { p: provider.value } } },
    { title: pm.data.value?.manga.title ?? mangaID.value }
  ],
  { providers: 1, 'library-manga': 2 }
)

const key = (c: ProviderChapter) => `${c.volume}/${c.number}`
const order = computed(() => volumeOrder(chapters.data.value ?? []))
const volumed = computed(() => hasVolumes(chapters.data.value ?? []))
// the shown order and filters, in the query with a prefix; marks and downloads go by chapter
// number whatever the order
const table: Table<ProviderChapter> = useTable(
  computed(() => chapters.data.value),
  {
    number: { sort: (c) => c.number },
    title: { sort: (c) => c.title },
    volume: {
      sort: (c) => order.value(c),
      then: 'number',
      filter: (c) => (c.volume ? num(c.volume) : '')
    },
    downloaded: {
      sort: (c) => !!c.downloaded,
      filter: (c) => (c.downloaded ? 'downloaded' : 'not downloaded')
    },
    size: { sort: (c) => c.size },
    read: { sort: (c) => c.reads, filter: (c) => (c.reads ? 'read' : 'unread') }
  },
  'ch.',
  false,
  () => (volumed.value ? 'volume' : 'number')
)
const pager = usePager(table.rows, 100)
const canMark = computed(() => st.allows('POST /v1/history/mark'))
// the provider can't give it and the library doesn't have it: only marked
const blocked = (c: ProviderChapter) => !!c.unavailable && !c.downloaded
// the columns as the user set them, as the library manga's chapters
const columns = useColumns(
  'provider-chapters',
  providerChapterColumns(() => volumed.value)
)
const phoneVolume = (v: number) => (columns.hidden('volume') ? undefined : v)
const sel = useSelection(table.rows, key, (c) => canMark.value || !c.unavailable)
const selected = sel.selected
// continue: the first chapter above the highest read (the server's), none when all are read
const next = computed(() => chapters.data.value?.find((c) => c.next))
// next is the first chapter: nothing to continue
const starting = computed(
  () => !!next.value && !chapters.data.value?.some((c) => order.value(c) < order.value(next.value!))
)

// read marks: of the selected chapters, a row's, or up to a row's ("-12")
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
// bound to nothing yet: what adding or downloading it would bind, shown as not saved. Asked
// after the page: it may search the metadata site
const proposed = useLoad(() => {
  const d = pm.data.value
  return d && !d.library && !d.bindings.length
    ? ok(
        client.GET('/v1/providers/{provider}/manga/match', {
          params: { path: { provider: provider.value }, query: { manga_id: mangaID.value } }
        })
      )
    : Promise.resolve([])
}, [() => pm.data.value])
const badges = computed(() => {
  const d = pm.data.value
  if (!d) return []
  const lib = libDetail.data.value
  if (d.library && lib) return libraryBadges(lib.bindings, lib.manga.metadata_ids, providers.name)
  if (!d.bindings.length)
    return (proposed.data.value ?? []).map((b) => ({
      source: b.source,
      id: b.id,
      origin: b.origin,
      score: b.score,
      proposed: true,
      why: t('metadata.proposed')
    }))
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
// the library's record and versions of the downloaded chapters, by path: a processed one says
// so, its original (not kept) can be got again
const libChapters = useLoad(async () => {
  const lib = pm.data.value?.library
  if (!lib) return undefined
  const params = { path: { id: lib } }
  const [list, versions] = await Promise.all([
    ok(client.GET('/v1/library/mangas/{id}/chapters', { params })),
    ok(client.GET('/v1/library/mangas/{id}/versions', { params }))
  ])
  return {
    downloads: new Map(list.map((c) => [c.download.path, c.download])),
    versions: byDownload(versions.versions)
  }
}, [() => pm.data.value?.library, () => changes.version])
const versionsOf = (c: ProviderChapter) => libChapters.data.value?.versions.get(c.path ?? '') ?? []
const processed = (c: ProviderChapter) => versionsOf(c).find((v) => v.active && v.kind === 'repack')
function originalOf(c: ProviderChapter) {
  const from = originalAgain(libChapters.data.value?.downloads.get(c.path ?? ''), versionsOf(c))
  return !c.unavailable &&
    from?.provider === provider.value &&
    st.allows('POST /v1/library/mangas/{id}/versions/fetch')
    ? from
    : undefined
}
// the chapter whose original is got again
const again = ref<{ path: string; from: { provider: string; manga_id: string } }>()
const againOpen = ref(false)
function getOriginal(c: ProviderChapter) {
  again.value = { path: c.path!, from: originalOf(c)! }
  againOpen.value = true
}
const inLibrary = computed(() => !!pm.data.value?.library && !!libDetail.data.value)
async function markChapters(which: string, unread = false) {
  if (
    await action.run(
      () => markReads({ provider: provider.value, manga_id: mangaID.value }, which, unread),
      (r) => marked(r, unread)
    )
  ) {
    sel.clear()
    chapters.reload()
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
    useToasts().push(
      'info',
      t('provider_manga.selected_skipped', { n: available.length, skipped }, available.length)
    )
}

// what a download gets, named on the row's download button and the toast
const processing = useDownloadProcessing(() => ({
  provider: provider.value,
  mangaId: mangaID.value
}))
// the chapters exactly as listed, one job; note: said after it
async function download(list: ProviderChapter[], note = '') {
  if (
    await action.run(
      () => downloadChapters(provider.value, mangaID.value, list),
      (j) => t('library.queued_processing', { title: j.title, processing: processing.label.value })
    )
  ) {
    if (note) useToasts().push('info', note)
    sel.clear()
  }
}
// the selected not downloaded, the others said; only downloaded ones selected are asked for
// again: the server skips the ones there in the format (download.skip_if_exists)
const selectedList = computed(() =>
  (chapters.data.value ?? []).filter((c) => selected.value.has(key(c)))
)
const selectedOpen = computed(() => selectedList.value.filter((c) => !c.unavailable))
const selectedMissing = computed(() => selectedOpen.value.filter((c) => !c.downloaded))
const toDownload = computed(() =>
  selectedMissing.value.length ? selectedMissing.value : selectedOpen.value
)
function downloadSelected() {
  const unavailable = selectedList.value.filter((c) => c.unavailable).map((c) => c.number)
  if (!selectedMissing.value.length)
    return download(
      toDownload.value,
      [t('provider_manga.download_again'), leftOut({ unavailable })].filter(Boolean).join(' ')
    )
  const downloaded = selectedOpen.value.filter((c) => c.downloaded).map((c) => c.number)
  return download(toDownload.value, leftOut({ downloaded, unavailable }))
}

// add to library: before downloading (MANGA-123)
const addOpen = ref(false)
const canAdd = computed(
  () => !!pm.data.value && !pm.data.value.library && st.allows('POST /v1/library')
)

// a downloaded chapter opens its file, another one is read online
const canRead = (c: ProviderChapter) =>
  (c.downloaded && !!c.path && !!pm.data.value?.library) ||
  (!blocked(c) && st.allows('GET /v1/providers/{provider}/pages'))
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
    @enabled="(pm.load(), chapters.reload())"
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
          v-if="next && canRead(next)"
          :chapter="next.number"
          :title="next.title"
          :start="starting"
          @click="read(next)"
        />
        <button
          v-if="canAdd"
          v-shortcut="{ keys: 'a', what: t('provider_manga.add') }"
          class="opens btn btn-sm btn-primary"
          :title="t('provider_manga.add_tip')"
          data-test="add-to-library"
          @click="addOpen = true"
        >
          <i class="bi bi-plus-lg" /> {{ t('provider_manga.add') }}
        </button>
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
            :label="t('library.source.id_label')"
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
          <RefreshDataButton :provider="provider" :manga-id="mangaID" item @refreshed="pm.load()" />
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
        :key="badges.map((b) => ('proposed' in b ? '' : b.source + b.id)).join() + trackingKey"
        :provider="provider"
        :manga-id="mangaID"
        :title="pm.data.value.manga.title"
        @marked="chapters.reload()"
        @link="(s) => metaIDs?.bind(s)"
      />
    </MangaHeader>

    <div ref="tabRow" class="tool-row pinned-bar pin-wide flex-wrap mb-2">
      <h5 class="mb-0">
        {{ t('provider_manga.chapters') }}
        <small v-if="chapters.data.value" class="text-secondary">{{
          chapters.data.value.length
        }}</small>
      </h5>
      <SelectionBar
        :count="selected.size"
        :busy="action.busy.value"
        :marks="canMark"
        @mark="markSelected"
        @unselect="sel.clear()"
      >
        <button
          v-if="st.allows('POST /v1/downloads')"
          class="btn btn-sm btn-primary"
          :disabled="action.busy.value || !toDownload.length"
          data-test="download-selected"
          @click="downloadSelected"
        >
          <i class="bi bi-download me-1" />{{ t('provider_manga.download')
          }}<template v-if="toDownload.length !== selected.size">
            ({{ toDownload.length }})</template
          >
        </button>
      </SelectionBar>
      <span class="me-auto" />
      <DownloadProcessingBadge
        v-if="st.allows('POST /v1/downloads')"
        :provider="provider"
        :manga-id="mangaID"
        :title="pm.data.value.manga.title"
      />
      <ListedAge :found="chapters" />
      <button
        v-if="st.allows('POST /v1/downloads')"
        class="btn btn-sm btn-outline-secondary"
        @click="selectMissing"
      >
        {{ t('provider_manga.select_missing') }}
      </button>
    </div>
    <LoadState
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
    <div class="phone-x-scroll">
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
            :class="{ 'table-active': selected.has(key(c)), 'text-secondary': blocked(c) }"
          >
            <td>
              <SelectBox
                v-if="canSelect"
                data-test="select-chapter"
                :disabled="!canMark && !!c.unavailable"
                :sel="sel"
                :row="c"
              />
            </td>
            <ColumnCells
              :cols="columns.shown.value"
              :cell-class="{ volume: 'small', size: 'small text-nowrap' }"
            >
              <template #number
                ><ChapterNumber :number="c.number" :volume="phoneVolume(c.volume)"
              /></template>
              <template #title>
                <span v-if="blocked(c)"
                  >{{ c.title }}<UnavailableBadge :reason="c.unavailable!" :url="c.external_url"
                /></span>
                <a
                  v-else-if="canRead(c)"
                  href="#"
                  class="text-decoration-none"
                  @click.prevent="read(c)"
                  >{{ c.title }}</a
                >
                <span v-else>{{ c.title }}</span>
              </template>
              <template #volume>{{ c.volume ? num(c.volume) : '' }}</template>
              <template #downloaded
                ><i
                  v-if="c.downloaded"
                  class="bi bi-download text-success"
                  :title="t('provider_manga.downloaded')" /><i
                  v-if="processed(c)"
                  class="bi bi-gear text-secondary ms-1"
                  :title="versionLabel(processed(c)!, providers.name)"
                  data-test="processed"
              /></template>
              <template #size
                ><span data-test="chapter-size">{{ c.size ? size(c.size) : '' }}</span></template
              >
              <template #read><ReadMark :reads="c.reads" :reading="c.reading" /></template>
            </ColumnCells>
            <td class="col-fit text-end" data-test="row-tools">
              <button
                v-if="canRead(c)"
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
                @click="download([c])"
              >
                <i class="bi bi-download" />
              </button>
              <button
                v-else-if="originalOf(c)"
                class="opens btn btn-sm btn-link py-0"
                :title="t('provider_manga.get_original', { n: num(c.number) })"
                data-test="get-original"
                @click="getOriginal(c)"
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
    </div>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>

  <AddToLibraryDialog
    :open="addOpen"
    :provider="provider"
    :manga-id="mangaID"
    :title="pm.data.value?.manga.title ?? mangaID"
    @close="addOpen = false"
  />
  <VersionFetchDialog
    v-if="pm.data.value?.library"
    :open="againOpen"
    :manga="pm.data.value.library"
    :title="pm.data.value.manga.title"
    :paths="again ? [again.path] : []"
    :original="again?.from"
    @close="againOpen = false"
  />
</template>
