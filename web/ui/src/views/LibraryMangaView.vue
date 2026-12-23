<script setup lang="ts">
import UnfoldBox from '@/components/UnfoldBox.vue'
import { stateClass } from '@/composables/jobKinds'
import HelpText from '@/components/HelpText.vue'
import FileChip from '@/components/FileChip.vue'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import ReadMark from '@/components/ReadMark.vue'
import MangaChoices from '@/components/MangaChoices.vue'
import SelectBox from '@/components/SelectBox.vue'
import { useSelection } from '@/composables/useSelection'
import SourceBadge from '@/components/SourceBadge.vue'
import FolderBadge from '@/components/FolderBadge.vue'
import SearchBar from '@/components/SearchBar.vue'
import ProviderMangaField from '@/components/ProviderMangaField.vue'
import TimeText from '@/components/TimeText.vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { chapterFileURL, coverURL } from '@/api/urls'
import type {
  LibraryChapter,
  LibrarySource,
  ProviderChapter,
  ChapterSource,
  VolumeChapterRef
} from '@/api/schemas'
import ChapterNumber from '@/components/ChapterNumber.vue'
import ChoiceBoxes from '@/components/ChoiceBoxes.vue'
import FormModal from '@/components/FormModal.vue'
import HoldDialog from '@/components/HoldDialog.vue'
import ExpandLine from '@/components/ExpandLine.vue'
import { vShortcut } from '@/composables/shortcuts'
import MangaSettingsDialog, { type MangaAction } from '@/components/MangaSettingsDialog.vue'
import { useWatching } from '@/stores/watching'
import OriginDialog from '@/components/OriginDialog.vue'
import ListedAge from '@/components/ListedAge.vue'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SortTh from '@/components/SortTh.vue'
import TrackingPanel from '@/components/TrackingPanel.vue'
import { usePager } from '@/composables/usePager'
import { rewriteMetadata } from '@/composables/rewriteMetadata'
import DropMenu from '@/components/DropMenu.vue'
import MangaHeader from '@/components/MangaHeader.vue'
import MetaIDs from '@/components/MetaIDs.vue'
import { libraryBadges } from '@/composables/libraryLinks'
import ReadNextButton from '@/components/ReadNextButton.vue'
import AllReadPill from '@/components/AllReadPill.vue'
import { leftOut } from '@/composables/leftOut'
import { useDownloadProcessing } from '@/composables/downloadProcessing'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import HiddenRows from '@/components/HiddenRows.vue'
import InFileBadge from '@/components/InFileBadge.vue'
import SelectionBar from '@/components/SelectionBar.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import { useLoad } from '@/composables/useLoad'
import { usePinned } from '@/composables/usePinned'
import { useSlugRoute } from '@/composables/slugRoute'
import { useAction } from '@/composables/useAction'
import { useTable, type Table } from '@/composables/useTable'
import { chapter, markReads, marked, numbers } from '@/composables/markReads'
import { num } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan, type ChapterPick } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import { useProviders } from '@/stores/providers'
import ProviderName from '@/components/ProviderName.vue'
import CoversPanel from '@/components/CoversPanel.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import VersionRow from '@/components/VersionRow.vue'
import VersionToggle from '@/components/VersionToggle.vue'
import FileFormat from '@/components/FileFormat.vue'
import RowTools from '@/components/RowTools.vue'
import ColumnCells from '@/components/ColumnCells.vue'
import ColumnsMenu from '@/components/ColumnsMenu.vue'
import { useColumns } from '@/composables/useColumns'
import { hasVolumes, libraryChapterColumns, volumeOrder } from '@/composables/chapterColumns'
import ChapterInfoDialog from '@/components/ChapterInfoDialog.vue'
import UnavailableBadge from '@/components/UnavailableBadge.vue'
import VersionFetchDialog from '@/components/VersionFetchDialog.vue'
import RepackDialog from '@/components/RepackDialog.vue'
import CompareDialog, { type CompareSide } from '@/components/CompareDialog.vue'
import InfoTip from '@/components/InfoTip.vue'
import ProcessingDialog from '@/components/ProcessingDialog.vue'
import SetVolumeDialog from '@/components/SetVolumeDialog.vue'
import SizeWithVersions from '@/components/SizeWithVersions.vue'
import VolumesPanel from '@/components/VolumesPanel.vue'
import ZipButton from '@/components/ZipButton.vue'
import {
  baseOf,
  byDownload,
  comparable,
  originOf,
  pdfHelp,
  versionLabel
} from '@/composables/versions'
import type { ChapterVersion } from '@/api/schemas'
import { useQueryRef } from '@/composables/useQueryRef'
import {
  downloadChapters,
  downloadMissingSpec,
  missingChapters,
  marksChapter,
  useProviderChapters,
  withReads
} from '@/composables/providerChapters'

const route = useRoute()
const router = useRouter()
const id = computed(() => Number(route.params.id))
const changes = useChanges()
const jobs = useJobs()
const plan = usePlan()
const action = useAction()
const st = useStatus()
const { t } = useI18n()

const detail = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}', { params: { path: { id: id.value } } })),
  [id, () => changes.version]
)
const chapters = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/chapters', { params: { path: { id: id.value } } })),
  [id, () => changes.version, () => jobs.finished]
)
// the chapters' versions (MANGA-102): a tree below each chapter's row, badges on it
const versions = useLoad(
  () =>
    st.allows('GET /v1/library/mangas/{id}/versions')
      ? ok(client.GET('/v1/library/mangas/{id}/versions', { params: { path: { id: id.value } } }))
      : Promise.resolve(undefined),
  [id, () => changes.version, () => jobs.finished]
)
const versionMap = computed(() => byDownload(versions.data.value?.versions))
const versionsOf = (c: LibraryChapter) => versionMap.value.get(c.download.path) ?? []
const activeOf = (c: LibraryChapter) => versionsOf(c).find((v) => v.active)
const alternatives = (c: LibraryChapter) => versionsOf(c).filter((v) => !v.active)
const withVersionsSize = (c: LibraryChapter) =>
  alternatives(c).reduce((n, v) => n + v.size, c.download.size ?? 0)
// the chapters whose other versions show, collapsed by default; in the URL: "all" or their numbers
const openVersions = useQueryRef('versions')
const chapterKey = (c: LibraryChapter) => chapter(c.download.volume, c.download.chapter)
const withVersions = computed(() =>
  sorted.value.filter((c) => alternatives(c).length).map(chapterKey)
)
const openSet = computed(
  () =>
    new Set(
      openVersions.value === 'all'
        ? withVersions.value
        : openVersions.value.split(',').filter(Boolean)
    )
)
const isOpen = (c: LibraryChapter) => openSet.value.has(chapterKey(c))
const toggleAllVersions = () => (openVersions.value = allOpen.value ? '' : 'all')
const allOpen = computed(
  () => withVersions.value.length > 0 && withVersions.value.every((k) => openSet.value.has(k))
)
function toggleVersions(c: LibraryChapter) {
  const s = new Set(openSet.value)
  if (!s.delete(chapterKey(c))) s.add(chapterKey(c))
  openVersions.value = withVersions.value.every((k) => s.has(k)) ? 'all' : [...s].join(',')
}
// another provider: versions of the given chapters (a row's, the selected), else the
// dialog's choice (versions of every one, the chapters the source lacks, a new source)
const fetchOpen = ref(false)
const fetchPaths = ref<string[]>([])
// a processed chapter's original again, from where it came
const fetchLeftOut = ref('')
const fetchOriginal = ref<{ provider: string; manga_id: string }>()
// chapters the library lacks, from a provider picked there
const fetchMissing = ref<VolumeChapterRef[]>()
const canFill = computed(
  () => !!live.value && canDownload.value && st.allows('POST /v1/providers/{provider}/fill')
)
function openMissing(list: VolumeChapterRef[]) {
  openFetch([])
  fetchMissing.value = list
}
function openFetch(
  list: LibraryChapter[],
  original?: { provider: string; manga_id: string },
  left = ''
) {
  fetchLeftOut.value = left
  fetchPaths.value = list.map((c) => c.download.path)
  fetchOriginal.value = original
  fetchMissing.value = undefined
  fetchOpen.value = true
}
const canFetch = computed(
  () => !detail.data.value?.missing && st.allows('POST /v1/library/mangas/{id}/versions/fetch')
)
const fromOther = computed(
  () =>
    !detail.data.value?.missing &&
    ((sorted.value.length && st.allows('POST /v1/library/mangas/{id}/versions/fetch')) ||
      st.allows('POST /v1/providers/{provider}/fill') ||
      st.allows('POST /v1/library/move'))
)
const currentSource = computed(
  () => manga.value?.sources.find((s) => s.current) ?? manga.value?.sources[0]
)
// repack: a row's chapter, or the selected ones
const repackPaths = ref<string[]>([])
const repackLabel = ref('')
const repackLeftOut = ref('')
// a version row's: that version, not the chapter's active one
const repackVersion = ref<number>()
function openRepack(list: LibraryChapter[], version?: ChapterVersion, left = '') {
  repackLeftOut.value = left
  repackPaths.value = list.map((c) => c.download.path)
  repackLabel.value =
    list.length === 1
      ? version
        ? t('library.repack_label.chapter_from', {
            n: num(list[0]!.download.chapter),
            version: versionLabel(version, providerName)
          })
        : t('library.repack_label.chapter', { n: num(list[0]!.download.chapter) })
      : t('library.repack_label.chapters', { n: list.length }, list.length)
  repackVersion.value = version?.id
}
// the info dialog's chapter, and its version (a version row's)
const infoOf = ref<{ c: LibraryChapter; version?: number }>()
// the chapter's provider: where its file in use came from (its record's when the original of
// a repack wasn't kept)
const providerOf = (c: LibraryChapter) => {
  const a = activeOf(c)
  return (a && originOf(a, versionsOf(c)).provider) || c.download.provider
}
// the manga's processing of new chapters (MANGA-52)
const processingOpen = ref(false)
// two versions side by side: a repack's badge, or the banner once a repack job is done
const compare = ref<{ path: string; left: CompareSide; right: CompareSide }>()
function openCompare(v: ChapterVersion, base: ChapterVersion) {
  compare.value = {
    path: v.download,
    left: { version: base.id, label: versionLabel(base, providerName), about: base },
    right: { version: v.id, label: versionLabel(v, providerName), about: v }
  }
}
// a queued repack: its chapters and the newest version id then (its versions come after)
const repackJob = ref<{ paths: string[]; after: number }>()
function repackQueued(paths: string[]) {
  repackJob.value = {
    paths,
    after: Math.max(0, ...(versions.data.value?.versions ?? []).map((v) => v.id))
  }
}
// the repacked chapters with something to compare to (no original when it wasn't kept)
const repacked = computed(() => {
  const job = repackJob.value
  if (!job) return []
  return job.paths.flatMap((path) => {
    const vs = versionMap.value.get(path) ?? []
    const v = vs
      .filter((x) => x.kind === 'repack' && x.id > job.after)
      .sort((a, b) => b.id - a.id)[0]
    const base = baseOf(vs)
    const c = sorted.value.find((x) => x.download.path === path)
    return v && base && comparable(v, base) && c
      ? [{ v, base, number: num(c.download.chapter) }]
      : []
  })
})
// a repack in use that can't be compared with the original: one of them is a PDF
function pdfActive(c: LibraryChapter): boolean {
  const a = activeOf(c)
  const b = baseOf(versionsOf(c))
  return a?.kind === 'repack' && !!b && b.id !== a.id && !comparable(a, b)
}
const providers = useProviders()
const providerName = providers.name

// Find chapters: the current provider's chapters merged into the table, the ones the library
// lacks as rows of their own; view state only (Clear drops them, nothing is deleted). One list
// per manga, shared with the read next pill and Download all missing (useProviderChapters);
// a list the server keeps shows on load, without asking the site
type Row = LibraryChapter & { missing?: ProviderChapter }
const finding = ref(false)
const live = computed(() => {
  const s = currentSource.value
  return s && !detail.data.value?.missing && !providers.offReason(s.provider) ? s : undefined
})
const canFind = computed(() => !!live.value && st.allows('GET /v1/providers/{provider}/chapters'))
const findable = computed(() => canFind.value && !finding.value && !found.loading.value)
const canDownload = computed(() => canFind.value && st.allows('POST /v1/downloads'))
const found = useProviderChapters(
  () => live.value,
  () => (finding.value = true)
)
// Find asks the site; a kept list is already there
watch(finding, (f) => f && !found.data.value && found.get(true).catch(() => {}))
watch(id, () => {
  finding.value = false
  found.reset()
})
// downloaded since the list was asked: the library's chapters have them by number, as the list's downloaded
const have = computed(() => new Set(sorted.value.map((c) => c.download.chapter)))
const haveVolumes = computed(
  () => new Set(sorted.value.map((c) => `v${c.download.volume}:${c.download.chapter}`))
)
const listed = (list: ProviderChapter[]) =>
  list.map((c) => {
    if (c.volume_extra && haveVolumes.value.has(`v${c.volume}:${c.number}`))
      return { ...c, volume_extra: undefined, downloaded: true }
    // a volume_extra one stays the server's: its number is another volume's chapter
    return !c.downloaded && !c.volume_extra && have.value.has(c.number)
      ? { ...c, downloaded: true }
      : c
  })
function clearFound() {
  finding.value = false
  found.reset()
}
// the found list with the library's reads and the next chapter after them, as they are now
const foundList = computed(() =>
  withReads(
    listed(found.data.value ?? []),
    sorted.value.map((c) => ({
      volume: c.download.volume,
      number: c.download.chapter,
      reads: c.reads
    }))
  )
)
const missingRows = computed<Row[]>(() => {
  const s = live.value
  if (!finding.value || !s) return []
  return foundList.value
    .filter((c) => !c.downloaded)
    .map((c) => ({
      download: {
        path: `missing:${c.volume}/${c.number}/${c.url ?? c.title}`,
        provider: s.provider,
        manga_id: s.manga_id,
        manga_title: s.title ?? '',
        volume: c.volume,
        chapter: c.number,
        chapter_title: c.title,
        format: '',
        pages: 0,
        downloaded: ''
      },
      reads: c.reads,
      missing: c
    }))
})
function readOnline(c: ProviderChapter) {
  const s = live.value
  if (s)
    router.push({
      name: 'read-online',
      params: { provider: s.provider, manga: s.manga_id },
      query: { chapter: String(c.number), volume: String(c.volume) }
    })
}
// what a download of the manga gets, named on the row's download button and its toast
const processing = useDownloadProcessing(() => ({ library: id.value }))
async function downloadOne(c: ProviderChapter) {
  const s = live.value
  if (s)
    await action.run(
      () => downloadChapters(s.provider, s.manga_id, [c]),
      (j) => t('library.queued_processing', { title: j.title, processing: processing.label.value })
    )
}
async function downloadSelected() {
  const s = live.value
  const missing = selectedMissing.value.map((r) => r.missing!)
  const list = toDownload.value
  const left = leftOut({
    downloaded: selectedRepack.value.map((c) => c.download.chapter),
    gone: gone.value,
    unavailable: missing.filter((c) => c.unavailable).map((c) => c.number)
  })
  if (
    s &&
    (await action.run(
      () => downloadChapters(s.provider, s.manga_id, list),
      (j) => t('library.queued', { title: j.title })
    ))
  ) {
    if (left) useToasts().push('info', left)
    sel.clear()
  }
}
// one: only that chapter (the all read pill's Download chapter N), its plan the same
function downloadMissing(one?: ProviderChapter) {
  const s = live.value
  if (!s || !manga.value) return
  finding.value = true
  plan.open(
    downloadMissingSpec({
      list: one
        ? () => Promise.resolve([one])
        : async (refresh) => listed(await found.get(refresh)),
      listed: one
        ? undefined
        : () =>
            found.at.value
              ? {
                  at: found.at.value,
                  expires: found.expires.value,
                  cache: found.cache.value === 'provider' ? 'provider' : 'shared'
                }
              : undefined,
      one: one?.number,
      provider: s.provider,
      mangaId: s.manga_id,
      title: manga.value.title,
      folder: manga.value.path,
      libraryPath: manga.value.library_path
    })
  )
}

const info = computed(() => detail.data.value?.info)
// what can be done to the manga, once for the Settings menu and popup
const settingsOpen = ref(false)
const moreShowing = ref(false)
const watching = useWatching()
const watchActions = computed(() => {
  const s = currentSource.value
  if (!s) return []
  const watched = watchOf(s)?.id
  const m = {
    provider: s.provider,
    mangaId: s.manga_id,
    title: manga.value?.title,
    changed: () => detail.load()
  }
  return [
    {
      key: 'more-watch',
      section: 'watch' as const,
      icon: watched ? 'bi-eye-slash' : 'bi-eye',
      label: t(watched ? 'watches.item.stop' : 'watches.item.watch'),
      if: st.allows(watched ? 'DELETE /v1/watches/{id}' : 'POST /v1/watches'),
      run: () => (watched ? watching.stop(watched, m) : watching.start(m))
    }
  ]
})
const actions = computed(() => {
  const d = detail.data.value
  if (!d) return []
  const list: (MangaAction & { if: boolean })[] = [
    {
      key: 'move',
      section: 'provider',
      icon: 'bi-arrow-left-right',
      label: moveWord.value,
      if: st.allows('POST /v1/library/move'),
      run: () => (moveOpen.value = true)
    },
    {
      key: 'retitle',
      section: 'provider',
      icon: 'bi-input-cursor-text',
      label: t('library.action.retitle'),
      tip: t('library.action.retitle_tip'),
      if: st.allows('POST /v1/library/mangas/{id}/retitle'),
      run: () => (retitleOpen.value = true)
    },
    {
      key: 'rebind',
      section: 'bindings',
      icon: 'bi-arrow-repeat',
      label: t('metadata.bind.rebind_all'),
      settingsOnly: true,
      if: st.allows('POST /v1/library/links'),
      run: () => metaIDs.value?.bind()
    },
    ...watchActions.value,
    {
      key: 'hold',
      section: 'watch',
      icon: 'bi-pause-circle',
      label: t('library.action.hold'),
      if: st.allows('POST /v1/library/mangas/{id}/hold'),
      run: () => (holdOpen.value = true)
    },
    {
      key: 'merge',
      section: 'folder',
      icon: 'bi-intersect',
      label: t('library.action.merge'),
      tip: t('library.action.merge_tip'),
      if: st.allows('POST /v1/library/merge'),
      run: () => (mergeOpen.value = true)
    },
    {
      key: 'rename',
      section: 'folder',
      icon: 'bi-pencil',
      label: t('library.action.rename'),
      tip: t('library.action.rename_tip'),
      if: st.allows('POST /v1/library/rename'),
      run: rename
    },
    {
      key: 'mark',
      section: 'folder',
      icon: 'bi-tag',
      label: t('library.action.write_marker'),
      if: !d.marker && !d.missing && st.allows('POST /v1/library/mark'),
      run: mark
    },
    {
      key: 'rewrite-metadata',
      section: 'bindings',
      icon: 'bi-file-earmark-text',
      label: t('library.action.rewrite'),
      tip: t('library.action.rewrite_tip'),
      if: !d.missing && st.allows('POST /v1/library/rewrite-metadata'),
      run: () => plan.open(rewriteMetadata([id.value], d.manga.title))
    },
    {
      key: 'processing',
      section: 'processing',
      icon: 'bi-sliders',
      label: t('library.action.processing'),
      tip: t('library.action.processing_tip'),
      if: st.allows('PUT /v1/library/mangas/{id}/versions/processing'),
      run: () => (processingOpen.value = true)
    },
    {
      key: 'forget',
      section: 'remove',
      icon: 'bi-eraser',
      label: t('library.action.forget'),
      danger: true,
      if: !!d.missing && st.allows('POST /v1/library/forget'),
      run: forget
    },
    {
      key: 'delete-manga',
      section: 'remove',
      icon: 'bi-trash',
      label: t('library.action.delete'),
      danger: true,
      if: !d.missing && st.allows('POST /v1/library/delete'),
      run: deleteManga
    }
  ]
  return list.filter((a) => a.if)
})
const moreActions = computed(() => actions.value.filter((a) => !a.settingsOnly))
// the metadata ids, one badge each: the sources' bindings and the manga's own ids (the
// default ★ is the downloads' metadata: the current source's, which comes first), where
// each comes from in the tooltip
const metaBadges = computed(() =>
  libraryBadges(detail.data.value?.bindings ?? [], manga.value?.metadata_ids ?? [], providerName)
)

const manga = computed(() => detail.data.value?.manga)
// a list the server keeps shows the found chapters at once (no site request)
watch(
  () => canFind.value && live.value && `${live.value.provider}/${live.value.manga_id}`,
  (k) => {
    if (k && !found.data.value)
      void found.load().then((l) => {
        if (l && live.value) finding.value = true
      })
  },
  { immediate: true }
)
useSlugRoute(() => manga.value?.slug)
// the chapters or the covers, in the URL
const tab = useQueryRef('tab', 'chapters')
// the cover.jpg's hash once the covers tab changed it, so the header doesn't show the cached one
const coverV = ref('')
const added = computed(() => manga.value?.state === 'added')
crumbs(() => [
  { title: t('library.crumb'), to: { name: 'library' } },
  { title: manga.value?.title ?? `#${id.value}` }
])

const byNumber = (a: LibraryChapter, b: LibraryChapter) =>
  a.download.volume - b.download.volume || a.download.chapter - b.download.chapter
const sorted = computed(() => [...(chapters.data.value ?? [])].sort(byNumber))
// the table's: the downloaded chapters and the found ones not downloaded
const rows = computed<Row[]>(() =>
  missingRows.value.length ? [...sorted.value, ...missingRows.value].sort(byNumber) : sorted.value
)
// the volume it's shown in: as set or looked up, a found one's as listed
const volumeOf = (c: Row) => (c.missing ? c.download.volume : (c.volume ?? 0))
const position = (c: Row) => ({ volume: volumeOf(c), number: c.download.chapter })
const order = computed(() => volumeOrder(rows.value.map(position)))
const volumed = computed(() => hasVolumes(rows.value.map(position)))
// the shown order and filters, in the query with a prefix; marks go by chapter (and volume) whatever the order
const table: Table<Row> = useTable(
  rows,
  {
    number: { sort: (c) => c.download.chapter },
    title: { sort: (c) => c.download.chapter_title },
    volume: {
      sort: (c) => order.value(position(c)),
      then: 'number',
      filter: (c) => (volumeOf(c) ? num(volumeOf(c)) : '')
    },
    provider: {
      sort: (c) => c.download.provider,
      filter: (c) => c.download.provider,
      label: providerName,
      provider: true
    },
    format: { sort: (c) => c.download.format, filter: (c) => c.download.format },
    size: { sort: (c) => c.download.size },
    downloaded: { sort: (c) => c.download.downloaded },
    read: { sort: (c) => c.reads, filter: (c) => (c.reads ? 'read' : 'unread') },
    pages: { sort: (c) => c.download.pages },
    versions: { sort: (c) => alternatives(c).length },
    last_read: { sort: (c) => c.last_read },
    file: { sort: (c) => c.download.path }
  },
  'ch.',
  false,
  () => (volumed.value ? 'volume' : 'number')
)
const pager = usePager(table.rows, 100)
// the columns as the user set them, the library list's way (a per-user layout on the server)
const columns = useColumns(
  'chapters',
  libraryChapterColumns(() => volumed.value)
)
const phoneVolume = (v: number) => (columns.hidden('volume') ? undefined : v)
// a chapter row's cells beyond the column's own class
const chapterCells = {
  volume: 'small',
  provider: 'small',
  format: 'small',
  size: 'small text-nowrap',
  downloaded: 'small',
  pages: 'small',
  versions: 'small',
  last_read: 'small'
}
const baseName = (path: string) => path.slice(path.lastIndexOf('/') + 1)
// continue: the first chapter above the highest read (the server's); every downloaded one
// read, the found one on the provider (read online); none when all are read
const next = computed<Row | undefined>(
  () => sorted.value.find((c) => c.next) ?? missingRows.value.find((r) => r.missing!.next)
)
// next is the first chapter: nothing to continue
const starting = computed(
  () => !!next.value && !rows.value.some((c) => c.download.chapter < next.value!.download.chapter)
)
// every downloaded chapter read: the All read pill finds the provider's next (online, or to
// download) in the read button's place
const allRead = computed(
  () => sorted.value.length > 0 && !sorted.value.some((c) => c.next) && canFind.value
)
// the provider's next chapter after the reads: undefined until found, null when there's none
const nextOnline = computed<ProviderChapter | null | undefined>(() => {
  if (!finding.value || !found.data.value) return undefined
  return missingRows.value.find((r) => r.missing!.next && !r.missing!.unavailable)?.missing ?? null
})

// read marks: of the selected chapters, a row's, or up to a row's ("-12")
const canMark = computed(() => st.allows('POST /v1/history/mark'))
const canSelect = computed(() => canMark.value || canDownload.value)
const sel = useSelection(
  table.rows,
  (c) => c.download.path,
  (c) => canMark.value || !c.missing?.unavailable
)
const selected = sel.selected
// trackingKey reloads the tracking panel: a mark read counts there
const trackingKey = ref(0)
const metaIDs = ref<InstanceType<typeof MetaIDs>>()
// the chapters' row pins under the tabs once it reaches them, the table's header under it
const tabRow = ref<HTMLElement>()
usePinned(tabRow, '--bar-h')
// ?bind=1 opens the bind search (a change of source's "Bind metadata first")
watch(
  [() => route.query.bind, metaIDs],
  ([bind, m]) => {
    if (!bind || !m) return
    m.bind()
    const query = { ...route.query }
    delete query.bind
    void router.replace({ query })
  },
  { immediate: true }
)
// ?processing=1 opens the processing dialog (a download's processing badge's Change)
watch(
  () => route.query.processing,
  (p) => {
    if (!p) return
    processingOpen.value = true
    const query = { ...route.query }
    delete query.processing
    void router.replace({ query })
  },
  { immediate: true }
)
async function markChapters(which: string, unread = false) {
  // found chapters not downloaded are marked too: their source lists them to the server
  const s = missingRows.value.some((r) => marksChapter(which)(r.missing!)) ? live.value : undefined
  const target = { library_manga: id.value, provider: s?.provider, manga_id: s?.manga_id }
  if (
    await action.run(
      () => markReads(target, which, unread),
      (r) => marked(r, unread)
    )
  ) {
    sel.clear()
    found.mark(which, unread)
    chapters.load()
    trackingKey.value++
  }
}
// the site manga of the selected chapters, all from one provider (library origin)
const originOpen = ref(false)
// or a chapter's, from its info: it and those not linked like it
const linkFrom = ref<{ path: string; provider: string }>()
function linkChapter(c: LibraryChapter) {
  linkFrom.value = { path: c.download.path, provider: c.download.provider }
  infoOf.value = undefined
  originOpen.value = true
}
const selectedChapters = computed(() =>
  sorted.value.filter((c) => selected.value.has(c.download.path))
)
const selectedMissing = computed(() =>
  missingRows.value.filter((r) => selected.value.has(r.download.path))
)
const toDownload = computed(() =>
  selectedMissing.value.map((r) => r.missing!).filter((c) => !c.unavailable)
)
// whose volume is set by hand: the ticked chapters', or a volume's from its tab
const setVolumeOf = ref<{ chapters: VolumeChapterRef[]; now?: number }>()
const volumesFresh = ref(0)
// the volumes tab opens on the lookup, asked from Set volume
const lookupFirst = ref(false)
watch(tab, (now) => now === 'volumes' || (lookupFirst.value = false))
// the volumes tab's and Set volume's: the chapters at once, by the current provider's list
async function downloadRefs(refs: VolumeChapterRef[], from?: ChapterSource) {
  const s = live.value!
  // another provider's go into the manga's folder as a fill's do
  if (from) {
    const r = await ok(
      client.POST('/v1/providers/{provider}/fill', {
        params: { path: { provider: s.provider }, query: { apply: true } },
        body: {
          manga_id: s.manga_id,
          from: from.provider,
          from_manga_id: from.manga_id,
          missing: refs
        }
      })
    )
    if (!r.job)
      throw new Error(t('volumes.get.none_listed', { provider: providers.name(from.provider) }))
    return r.job
  }
  const list = listed(await found.get()).filter((c) =>
    refs.some((r) => r.number === c.number && (!r.apart || r.apart === c.volume))
  )
  const todo = missingChapters(
    list,
    list.some((c) => c.volumes_restart)
  )
  if (!todo.length)
    throw new Error(t('volumes.get.none_listed', { provider: providers.name(s.provider) }))
  return downloadChapters(s.provider, s.manga_id, todo)
}
const setSelectedVolume = () =>
  (setVolumeOf.value = {
    chapters: selectedChapters.value.map((c) => ({ number: c.download.chapter, apart: c.apart })),
    now: selectedChapters.value[0]?.volume
  })
function volumeSet() {
  setVolumeOf.value = undefined
  volumesFresh.value++
  sel.clear()
  void chapters.load()
}
// a gone file has nothing to repack
const selectedRepack = computed(() => selectedChapters.value.filter((c) => !isGone(c)))
// what the actions leave out, said in their dialogs and the download's toast
const notDownloaded = computed(() => ({
  missing: selectedMissing.value.map((r) => r.missing!.number)
}))
const gone = computed(() => selectedChapters.value.filter(isGone).map((c) => c.download.chapter))
// how many of the selected an action is for, when not all of them
const ofSelected = (list: unknown[]) =>
  list.length === selected.value.size ? '' : ` (${list.length})`
const selectedProviders = computed(() => [
  ...new Set(selectedChapters.value.map((c) => c.download.provider))
])
const markSelected = (unread: boolean) =>
  markChapters(
    numbers(
      rows.value
        .filter((c) => selected.value.has(c.download.path))
        .map((c) => chapter(c.download.volume, c.download.chapter))
    ),
    unread
  )

function read(c: Row) {
  if (c.missing) return readOnline(c.missing)
  router.push({ name: 'read-library', params: { id: id.value }, query: { path: c.download.path } })
}

// a chapter whose file is gone (a scan kept it for its other versions)
const isGone = (c: LibraryChapter) => !!c.download.gone

// one of its versions takes the gone file's place: the delete's takeover plan, its pick
function useVersion(c: LibraryChapter) {
  const body = { manga: id.value, chapter: c.download.path }
  plan.open({
    title: t('library.versions.use_version_title', { n: num(c.download.chapter) }),
    verb: t('library.versions.use_version'),
    run: change('POST', '/library/delete', body),
    choice: body
  })
}

function deleteChapter(c: LibraryChapter) {
  const body = { manga: id.value, chapter: c.download.path }
  plan.open({
    title: t('library.title.delete_chapter', { n: num(c.download.chapter) }),
    verb: t('plan.verb.delete'),
    run: change('POST', '/library/delete', body),
    choice: body
  })
}

function deleteManga() {
  plan.open({
    title: t('library.title.delete', { title: manga.value?.title }),
    verb: t('plan.verb.delete'),
    run: change('POST', '/library/delete', { manga: id.value }),
    onApplied: () => router.push({ name: 'library' })
  })
}

function forget() {
  plan.open({
    title: t('library.title.forget', { title: manga.value?.title }),
    verb: t('plan.verb.forget'),
    run: change('POST', '/library/forget', { mangas: [id.value] }),
    onApplied: () => router.push({ name: 'library' })
  })
}

function mark() {
  plan.open({
    title: t('library.title.mark', { title: manga.value?.title }),
    verb: t('plan.verb.write'),
    run: change('POST', '/library/mark', { mangas: [id.value] })
  })
}

function rename() {
  plan.open({
    title: t('library.title.rename', { title: manga.value?.title }),
    verb: t('plan.verb.rename'),
    run: change('POST', '/library/rename', { paths: [manga.value?.path], chapters: true })
  })
}

// bind: the manga's own metadata ids (its links: marker, folder tag, watches), one
// picked at a time, or removed

// link a provider (none yet) or change it: the folder and title follow the settings, the
// plan says how (a rename included)
const moveOpen = ref(false)
const moveWord = computed(() =>
  t(manga.value?.sources.length ? 'plan.verb.change_provider' : 'plan.verb.link_provider')
)
const move = ref({ provider: '', manga_id: '' })
// a scanned folder may have no title: its folder's name then
const moveName = computed(() => manga.value?.title || manga.value?.dir)
function planMove() {
  const body = { manga: id.value, ...move.value }
  const args = { title: moveName.value, provider: providerName(move.value.provider) }
  const title = manga.value?.sources.length
    ? t('library.title.change_provider', args)
    : t('library.title.link_provider', args)
  plan.open({
    title,
    verb: moveWord.value,
    run: change('POST', '/library/move', body),
    close: () => (moveOpen.value = false)
  })
}

// retitle: the titles of a provider's manga (the current one's too: it may have more by now)
const retitleOpen = ref(false)
const retitle = ref({ provider: '', manga_id: '' })
function planRetitle() {
  const body = { ...retitle.value }
  const from = providerName(retitle.value.provider)
  const pick: ChapterPick = {}
  plan.open({
    close: () => (retitleOpen.value = false),
    title: t('library.title.retitle', { title: manga.value?.title, from }),
    verb: t('plan.verb.retitle'),
    run: (apply, fields) =>
      change('POST', `/library/mangas/${id.value}/retitle`, { ...body, paths: pick.paths })(
        apply,
        fields
      ),
    pick
  })
}

// merge
const mergeOpen = ref(false)
const mergeQ = ref('')
const mergeOther = ref<number>()
const mergeKeepThis = ref(true)
const mergeList = (query: { q?: string; similar_to?: number }) =>
  mergeOpen.value
    ? ok(client.GET('/v1/library/mangas', { params: { query: { ...query, limit: 30 } } }))
    : Promise.resolve(undefined)
const candidates = useLoad(
  () => mergeList({ q: mergeQ.value.trim() || undefined }),
  [mergeOpen, mergeQ]
)
// the ones that may be the same manga, the rest behind a line; a search is in all of them
const similar = useLoad(() => mergeList({ similar_to: id.value }), [mergeOpen])
const likely = computed(() => (mergeQ.value.trim() ? [] : (similar.data.value?.mangas ?? [])))
const others = computed(() =>
  (candidates.data.value?.mangas ?? []).filter(
    (m) => m.id !== id.value && !likely.value.some((x) => x.id === m.id)
  )
)
const mergeRest = computed(
  () => (candidates.data.value?.total ?? 0) - (candidates.data.value?.mangas.length ?? 0)
)
const mergeManga = (n?: number) => [...likely.value, ...others.value].find((m) => m.id === n)
const mergeSides = computed(() => {
  const side = (value: boolean, m?: { title: string; dir?: string; chapters?: number }) => ({
    value,
    label: m?.title || m?.dir || '',
    help: [
      t(value ? 'library.merge_this' : 'library.merge_other'),
      m?.chapters !== undefined && t('library.choices.chapters', m.chapters)
    ]
      .filter(Boolean)
      .join(' · ')
  })
  return [side(true, manga.value), side(false, mergeManga(mergeOther.value))]
})
function planMerge() {
  if (!mergeOther.value) return
  const [keep, other] = mergeKeepThis.value
    ? [id.value, mergeOther.value]
    : [mergeOther.value, id.value]
  const titleOf = (n: number) =>
    (n === id.value ? manga.value?.title : mergeManga(n)?.title) ?? `#${n}`
  plan.open({
    close: () => (mergeOpen.value = false),
    title: t('library.title.merge', { other: titleOf(other), keep: titleOf(keep) }),
    verb: t('plan.verb.merge'),
    run: change('POST', '/library/merge', { keep, other }),
    onApplied: () =>
      keep !== id.value && router.push({ name: 'library-manga', params: { id: keep } })
  })
}

// hold marks
const holdOpen = ref(false)
const watchCoverage = computed(
  () => detail.data.value?.watches.find((w) => w.coverage && !w.needs_relink)?.coverage
)
const needsProvider = computed(
  () =>
    !!manga.value?.new_provider ||
    !!detail.data.value?.watches.some((w) => w.needs_relink && w.relink_kind === 'provider')
)

// a source's watch, if it has one
const watchOf = (s: LibrarySource) =>
  detail.data.value?.watches.find((w) => w.provider === s.provider && w.manga_id === s.manga_id)
</script>

<template>
  <LoadState :loading="detail.loading.value && !detail.data.value" :error="detail.error.value" />
  <template v-if="manga && detail.data.value">
    <MangaHeader
      :title="manga.title"
      :cover="coverURL(manga.id, coverV)"
      :description="info?.description"
      :genres="info?.genres"
      :tags="info?.tags"
    >
      <template #actions>
        <AllReadPill
          v-if="allRead"
          :provider="providerName(live!.provider)"
          :next="nextOnline === undefined ? undefined : (nextOnline?.number ?? null)"
          :finding="finding && found.loading.value"
          :can-download="canDownload"
          :processing="
            nextOnline
              ? t('library.chapters.download_row', {
                  n: num(nextOnline.number),
                  processing: processing.label.value
                })
              : undefined
          "
          @find="finding = true"
          @read="readOnline(nextOnline!)"
          @download="downloadMissing(nextOnline!)"
        />
        <ReadNextButton
          v-else-if="next"
          :chapter="next.download.chapter"
          :title="next.download.chapter_title"
          :start="starting"
          @click="read(next)"
        />
        <ZipButton v-if="sorted.length" :manga="manga.id" />
        <!-- again on Settings, open: every setting by section -->
        <DropMenu
          v-if="moreActions.length"
          v-shortcut="{
            keys: 's',
            what: t('shortcuts.settings'),
            run: () => (settingsOpen = true)
          }"
          align="end"
          :caret="false"
          data-test="more-actions"
          @opened="moreShowing = true"
          @closed="moreShowing = false"
          @toggled="(open) => !open && (settingsOpen = true)"
        >
          <template #toggle
            ><i class="bi bi-gear me-1" />{{ t('library.more')
            }}<span
              class="again-mark"
              :class="{ shown: moreShowing }"
              :title="moreShowing ? t('library.settings.again') : undefined"
              ><i class="bi bi-caret-down-fill" /><i class="bi bi-chevron-right" /></span
          ></template>
          <template v-for="(a, i) in moreActions" :key="a.key">
            <div v-if="a.danger && i && !moreActions[i - 1]!.danger" class="dropdown-divider" />
            <button
              class="opens dropdown-item"
              :class="{ 'text-danger': a.danger }"
              :title="a.tip"
              :data-test="a.key"
              @click="a.run()"
            >
              <i class="bi me-2" :class="a.icon" />{{ a.label }}
            </button>
          </template>
        </DropMenu>
      </template>
      <template #badges>
        <PublicationBadge
          v-if="manga.status || info?.publication_run || info?.year"
          :status="manga.status"
          :dates="info?.publication_run || info?.year"
        />
        <span v-if="detail.data.value.missing" class="badge text-bg-danger">{{
          t('library.badge.folder_missing')
        }}</span>
        <span
          v-if="added"
          class="badge text-bg-info"
          :title="t('library.badge.added_tip')"
          data-test="added-badge"
          >{{ t('library.badge.added') }}</span
        >
        <template v-if="!detail.data.value.marker && !detail.data.value.missing && !added">
          <button
            v-if="st.allows('POST /v1/library/mark')"
            type="button"
            class="opens badge text-bg-warning border-0"
            :title="t('library.badge.no_marker_fix_tip')"
            data-test="no-marker"
            @click="mark"
          >
            {{ t('library.badge.no_marker') }}
          </button>
          <span
            v-else
            class="badge text-bg-warning"
            :title="t('library.badge.no_marker_tip')"
            data-test="no-marker"
            >{{ t('library.badge.no_marker') }}</span
          >
        </template>
        <span v-if="manga.hold" class="badge" :class="stateClass.hold" data-test="hold-badge">{{
          t('library.badge.on_hold', { hold: manga.hold })
        }}</span>
        <span v-if="needsProvider" class="badge text-bg-warning" :title="manga.new_provider">{{
          t('library.badge.needs_provider')
        }}</span>
        <template v-if="!manga.sources.length">
          <button
            v-if="st.allows('POST /v1/library/move')"
            type="button"
            class="opens badge text-bg-warning border-0"
            :title="t('library.badge.no_provider_fix_tip')"
            data-test="no-provider"
            @click="moveOpen = true"
          >
            {{ t('library.badge.no_provider') }}
          </button>
          <span
            v-else
            class="badge text-bg-warning"
            :title="t('library.badge.no_provider_tip')"
            data-test="no-provider"
            >{{ t('library.badge.no_provider') }}</span
          >
        </template>
        <span v-for="s in manga.sources" :key="s.provider + s.manga_id" class="badge-join">
          <SourceBadge
            :source="s"
            :star="s.current && manga.sources.length > 1"
            :manga="manga.id"
            :watch="watchOf(s)?.id"
            @changed="detail.load()"
          />
          <button
            v-if="s === currentSource && st.allows('POST /v1/library/move')"
            type="button"
            class="opens badge text-bg-danger border-0"
            :title="t('library.badge.change_provider')"
            :aria-label="t('library.badge.change_provider')"
            data-test="change-provider"
            @click="moveOpen = true"
          >
            <i class="bi bi-arrow-left-right" />
          </button>
        </span>
        <!-- where the provider page has its "in the library": right after the providers -->
        <FolderBadge :path="manga.path" :size="manga.size" :all="manga.size_with_versions" />
        <WatchBadge
          v-for="w in detail.data.value.watches"
          :key="'w' + w.id"
          :id="w.id"
          :watch="w"
          :title="
            w.coverage && !w.needs_relink
              ? t('library.badge.watch_coverage', {
                  id: w.id,
                  provider: providerName(w.provider),
                  coverage: w.coverage
                })
              : t('library.badge.watch', { id: w.id, provider: providerName(w.provider) })
          "
        />
        <MetaIDs
          ref="metaIDs"
          :ids="metaBadges"
          :library="manga.id"
          :title="manga.title"
          :folder="manga.dir"
          scope="library"
          unbound
        />
      </template>
      <TrackingPanel
        v-if="st.allows('GET /v1/library/mangas/{id}/tracking')"
        :key="trackingKey"
        :manga="manga.id"
        :title="manga.title"
        @marked="chapters.load()"
        @link="(s) => metaIDs?.bind(s)"
      />
    </MangaHeader>

    <ul ref="tabRow" class="nav nav-tabs pinned-bar pin-wide mt-2 mb-2 align-items-end">
      <li class="nav-item">
        <a
          href="#"
          class="nav-link"
          :class="{ active: tab === 'chapters' }"
          data-test="tab-chapters"
          @click.prevent="tab = 'chapters'"
          >{{ t('library.tab.chapters') }}
          <small v-if="sorted.length" class="text-secondary">{{ sorted.length }}</small></a
        >
      </li>
      <li
        v-if="!detail.data.value.missing && st.allows('GET /v1/library/mangas/{id}/covers')"
        class="nav-item"
      >
        <a
          href="#"
          class="nav-link"
          :class="{ active: tab === 'covers' }"
          data-test="tab-covers"
          @click.prevent="tab = 'covers'"
          >{{ t('library.tab.covers') }}</a
        >
      </li>
      <li v-if="st.allows('GET /v1/library/mangas/{id}/volumes')" class="nav-item">
        <a
          href="#"
          class="nav-link"
          :class="{ active: tab === 'volumes' }"
          data-test="tab-volumes"
          @click.prevent="tab = 'volumes'"
          >{{ t('library.tab.volumes') }}</a
        >
      </li>
      <li v-if="tab === 'chapters'" class="nav-item ms-auto pb-1 tool-row" data-test="tab-actions">
        <template v-if="canFind">
          <button
            v-if="findable"
            v-shortcut="{ keys: 'c', what: t('library.chapters.find') }"
            type="button"
            class="btn btn-sm btn-outline-primary"
            :title="t('library.chapters.find_tip', { provider: providerName(live!.provider) })"
            data-test="find-chapters"
            @click="finding = true"
          >
            <i class="bi bi-search me-1" />{{ t('library.chapters.find') }}
          </button>
          <template v-else>
            <DownloadProcessingBadge v-if="canDownload" :library="manga.id" :title="manga.title" />
            <ListedAge :found="found" />
            <button
              v-if="found.data.value"
              type="button"
              class="btn btn-sm btn-outline-primary"
              :title="t('library.chapters.clear_tip')"
              data-test="clear-found"
              @click="clearFound"
            >
              <i class="bi bi-x-lg me-1" />{{ t('library.chapters.clear') }}
            </button>
          </template>
          <button
            v-if="canDownload"
            v-shortcut="{ keys: 'd', what: t('library.chapters.download_missing') }"
            type="button"
            class="opens btn btn-sm btn-primary"
            :title="
              t('library.chapters.download_missing_tip', {
                provider: providerName(live!.provider)
              })
            "
            data-test="download-missing"
            @click="downloadMissing()"
          >
            <i class="bi bi-download me-1" />{{ t('library.chapters.download_missing') }}
          </button>
        </template>
        <button
          v-else-if="!manga.sources.length && st.allows('POST /v1/library/move')"
          type="button"
          class="opens btn btn-sm btn-outline-primary"
          :title="t('library.chapters.link_provider_tip')"
          data-test="link-provider-tab"
          @click="moveOpen = true"
        >
          <i class="bi bi-link-45deg me-1" />{{ t('plan.verb.link_provider') }}
        </button>
        <button
          v-if="fromOther"
          v-shortcut="{ keys: 'o', what: t('library.chapters.from_other') }"
          type="button"
          class="opens btn btn-sm btn-outline-secondary"
          :title="t('library.chapters.from_other_tip')"
          data-test="from-other-provider"
          @click="openFetch([])"
        >
          <i class="bi bi-layers me-1" />{{ t('library.chapters.from_other') }}
        </button>
      </li>
    </ul>
    <SelectionBar
      v-if="tab === 'chapters' && selected.size"
      :count="selected.size"
      :busy="action.busy.value"
      :marks="canMark"
      @mark="markSelected"
      @unselect="sel.clear()"
    >
      <button
        v-if="selectedMissing.length && canDownload"
        class="btn btn-sm btn-primary"
        :disabled="action.busy.value || !toDownload.length"
        data-test="download-selected"
        @click="downloadSelected"
      >
        <i class="bi bi-download me-1" />{{ t('library.chapters.download_selected')
        }}{{ ofSelected(toDownload) }}
      </button>
      <template v-if="selectedChapters.length">
        <button
          v-if="st.allows('POST /v1/library/mangas/{id}/origin')"
          class="opens btn btn-sm btn-outline-primary"
          :disabled="selectedProviders.length !== 1 || !selectedProviders[0]"
          :title="
            selectedProviders.length === 1
              ? t('library.chapters.origin_tip', {
                  provider: providerName(selectedProviders[0]!)
                })
              : t('library.chapters.origin_one_provider')
          "
          data-test="origin-selected"
          @click="((linkFrom = undefined), (originOpen = true))"
        >
          {{ t('library.chapters.set_origin') }}{{ ofSelected(selectedChapters) }}
        </button>
        <button
          v-if="st.allows('POST /v1/library/mangas/{id}/versions/fetch')"
          class="opens btn btn-sm btn-outline-primary"
          :title="t('library.chapters.fetch_tip')"
          data-test="fetch-versions-selected"
          @click="openFetch(selectedChapters, undefined, leftOut(notDownloaded))"
        >
          {{ t('library.chapters.fetch') }}{{ ofSelected(selectedChapters) }}
        </button>
        <button
          v-if="selectedRepack.length && st.allows('POST /v1/library/mangas/{id}/repack')"
          class="opens btn btn-sm btn-outline-primary"
          :title="t('library.chapters.repack_tip')"
          data-test="repack-selected"
          @click="openRepack(selectedRepack, undefined, leftOut({ ...notDownloaded, gone }))"
        >
          {{ t('library.chapters.repack') }}{{ ofSelected(selectedRepack) }}
        </button>
        <button
          v-if="st.allows('POST /v1/library/mangas/{id}/volumes/tag')"
          class="opens btn btn-sm btn-outline-primary"
          :title="t('library.chapters.set_volume_tip')"
          data-test="set-volume-selected"
          @click="setSelectedVolume"
        >
          {{ t('library.chapters.set_volume') }}{{ ofSelected(selectedChapters) }}
        </button>
      </template>
    </SelectionBar>
    <CoversPanel
      v-if="tab === 'covers'"
      class="fade-in"
      :manga="manga.id"
      :title="manga.title"
      @active="(h) => (coverV = h)"
    />
    <VolumesPanel
      v-else-if="tab === 'volumes'"
      class="fade-in"
      :manga="manga.id"
      :title="manga.title"
      :lookup="lookupFirst"
      :fresh="volumesFresh"
      :download="canDownload ? downloadRefs : undefined"
      :can-other="canFill"
      @other="openMissing"
      @set="(chapters, now) => (setVolumeOf = { chapters, now })"
      @tagged="chapters.load()"
    />
    <section v-else class="fade-in">
      <LoadState v-if="finding" :error="found.error.value" />
      <LoadState
        :loading="chapters.loading.value && !chapters.data.value"
        :error="chapters.error.value"
        :empty="!rows.length && !(finding && found.loading.value)"
        :empty-text="t('library.chapters.none')"
      >
        <span v-if="canFind && live" data-test="find-hint">
          <i18n-t
            :keypath="
              finding
                ? 'library.chapters.none_either'
                : added
                  ? 'library.chapters.find_hint_into'
                  : 'library.chapters.find_hint'
            "
            scope="global"
            ><template #provider><ProviderName :id="live.provider" /></template
            ><template #folder><FileChip :path="manga.library_path ?? manga.path" /></template
          ></i18n-t>
        </span>
        <i18n-t
          v-else-if="added && manga.sources[0]"
          keypath="library.chapters.download_from"
          scope="global"
        >
          <template #source
            ><SourceBadge
              :source="manga.sources[0]"
              :manga="manga.id"
              :watch="watchOf(manga.sources[0])?.id"
              data-test="added-source"
              @changed="detail.load()"
          /></template>
          <template #folder><FileChip :path="manga.library_path ?? manga.path" /></template>
        </i18n-t>
      </LoadState>
      <div
        v-if="repacked.length"
        class="alert alert-success py-2 small d-flex align-items-center gap-2 flex-wrap"
        data-test="repack-done"
      >
        {{ t('library.chapters.repack_done') }}
        <button
          v-for="r in repacked.slice(0, 8)"
          :key="r.v.id"
          type="button"
          class="btn btn-sm btn-outline-success py-0"
          data-test="repack-compare"
          @click="openCompare(r.v, r.base)"
        >
          {{ t('library.chapters.repack_chapter', { n: r.number }) }}
        </button>
        <span v-if="repacked.length > 8" class="text-secondary">{{
          t('library.chapters.repack_others')
        }}</span>
        <button
          type="button"
          class="btn-close ms-auto"
          :aria-label="t('library.chapters.dismiss')"
          @click="repackJob = undefined"
        />
      </div>
      <HiddenRows :table="table" :total="rows.length" />
      <div class="phone-x-scroll">
        <table v-if="rows.length" class="table table-sm table-hover" data-test="chapters-table">
          <thead class="pinned-head pin-wide">
            <tr>
              <th v-if="canSelect" class="col-select">
                <SelectAllCheckbox :sel="sel" />
              </th>
              <SortTh
                v-for="col in columns.shown.value"
                :key="col.id"
                :t="table"
                :col="col.id"
                :columns="columns"
                :class="col.class"
              />
              <!-- the row tools' four groups: always there, last, with the columns button -->
              <th colspan="4" class="col-fit text-end text-nowrap" data-test="tools-head">
                <button
                  v-if="withVersions.length"
                  v-shortcut="{
                    keys: 'e',
                    what: t(
                      allOpen ? 'library.versions.collapse_all' : 'library.versions.expand_all'
                    )
                  }"
                  type="button"
                  class="btn btn-sm btn-link py-0 text-nowrap text-decoration-none"
                  data-test="versions-all"
                  @click="toggleAllVersions"
                >
                  <i
                    class="bi me-1"
                    :class="allOpen ? 'bi-arrows-collapse' : 'bi-arrows-expand'"
                  />{{
                    t(allOpen ? 'library.versions.collapse_all' : 'library.versions.expand_all')
                  }}
                </button>
                <ColumnsMenu :cols="columns" class="ms-1" />
              </th>
            </tr>
          </thead>
          <tbody
            v-for="c in pager.items.value"
            :key="c.download.path"
            :class="{ 'versions-open': !c.missing && isOpen(c) && alternatives(c).length }"
          >
            <tr
              v-if="c.missing"
              class="text-body-secondary"
              :class="{ 'table-active': selected.has(c.download.path) }"
              data-test="missing-row"
            >
              <td v-if="canSelect">
                <SelectBox
                  data-test="select-chapter"
                  :disabled="!canMark && !!c.missing.unavailable"
                  :sel="sel"
                  :row="c"
                />
              </td>
              <ColumnCells :cols="columns.shown.value" :cell-class="chapterCells">
                <template #number
                  ><ChapterNumber :number="c.download.chapter" :volume="phoneVolume(volumeOf(c))"
                /></template>
                <template #title>
                  <span v-if="c.missing.unavailable"
                    >{{ c.download.chapter_title
                    }}<UnavailableBadge
                      :reason="c.missing.unavailable"
                      :url="c.missing.external_url"
                  /></span>
                  <a
                    v-else
                    href="#"
                    class="text-body-secondary"
                    :title="t('library.chapters.read_online')"
                    @click.prevent="readOnline(c.missing)"
                    >{{ c.download.chapter_title }}</a
                  >
                  <span
                    class="badge text-bg-light border ms-1"
                    :title="
                      t('library.chapters.not_downloaded_tip', {
                        provider: providerName(c.download.provider)
                      })
                    "
                    data-test="not-downloaded"
                    ><i class="bi bi-cloud me-1" />{{ t('library.chapters.not_downloaded') }}</span
                  >
                </template>
                <template #volume>{{ volumeOf(c) ? num(volumeOf(c)) : '' }}</template>
                <template #provider><ProviderName :id="c.download.provider" /></template>
                <template #read
                  ><ReadMark :reads="c.reads" :reading="c.missing?.reading ?? c.reading"
                /></template>
              </ColumnCells>
              <RowTools>
                <template #read>
                  <button
                    v-if="!c.missing.unavailable"
                    class="btn btn-sm btn-link py-0"
                    :title="t('library.chapters.read_online')"
                    data-test="read-online"
                    @click="readOnline(c.missing)"
                  >
                    <i class="bi bi-book" />
                  </button>
                  <template v-if="canMark">
                    <button
                      class="btn btn-sm btn-link py-0"
                      :title="
                        c.reads
                          ? t('library.chapters.mark_unread')
                          : t('library.chapters.mark_read')
                      "
                      data-test="mark-chapter"
                      :disabled="action.busy.value"
                      @click="
                        markChapters(chapter(c.download.volume, c.download.chapter), !!c.reads)
                      "
                    >
                      <i :class="c.reads ? 'bi bi-eye-slash' : 'bi bi-check2-circle'" />
                    </button>
                    <button
                      class="btn btn-sm btn-link py-0"
                      :title="t('library.chapters.mark_up_to', { n: num(c.download.chapter) })"
                      data-test="mark-up-to"
                      :disabled="action.busy.value"
                      @click="markChapters(`-${chapter(c.download.volume, c.download.chapter)}`)"
                    >
                      <i class="bi bi-check2-all" />
                    </button>
                  </template>
                </template>
                <template #file>
                  <button
                    v-if="canDownload && !c.missing.unavailable"
                    class="btn btn-sm btn-link py-0"
                    :title="
                      t('library.chapters.download_row', {
                        n: num(c.missing.number),
                        processing: processing.label.value
                      })
                    "
                    data-test="download-chapter"
                    :disabled="action.busy.value"
                    @click="downloadOne(c.missing)"
                  >
                    <i class="bi bi-download" />
                  </button>
                </template>
              </RowTools>
            </tr>
            <tr
              v-else
              :class="{
                'table-active': selected.has(c.download.path),
                'text-secondary': isGone(c)
              }"
              :data-test="isGone(c) ? 'gone-row' : undefined"
            >
              <td v-if="canSelect">
                <SelectBox data-test="select-chapter" :sel="sel" :row="c" />
              </td>
              <ColumnCells
                :cols="columns.shown.value"
                :cell-class="{
                  ...chapterCells,
                  number: { 'tree-root': isOpen(c) && alternatives(c).length }
                }"
              >
                <template #number
                  ><ChapterNumber :number="c.download.chapter" :volume="phoneVolume(volumeOf(c))"
                /></template>
                <template #title>
                  <span v-if="isGone(c)">{{ c.download.chapter_title }}</span>
                  <a v-else href="#" class="text-decoration-none" @click.prevent="read(c)">{{
                    c.download.chapter_title
                  }}</a>
                  <span
                    v-if="isGone(c)"
                    class="badge text-bg-warning ms-1"
                    :title="t('library.versions.file_gone_tip')"
                    data-test="file-gone"
                    >{{ t('library.versions.file_gone') }}</span
                  >
                  <InFileBadge
                    v-if="c.in_file && columns.hidden('volume')"
                    icon
                    :volume="volumeOf(c)"
                  />
                  <VersionToggle
                    v-if="alternatives(c).length"
                    :count="alternatives(c).length"
                    :open="isOpen(c)"
                    :controls="
                      alternatives(c)
                        .map((v) => `version-${v.id}`)
                        .join(' ')
                    "
                    @toggle="toggleVersions(c)"
                  />
                  <VersionBadges
                    v-if="activeOf(c) && (alternatives(c).length || activeOf(c)!.kind === 'repack')"
                    class="ms-1"
                    :version="activeOf(c)!"
                    :alone="!alternatives(c).length"
                  />
                  <InfoTip v-if="pdfActive(c)" :text="pdfHelp" data-test="active-version-pdf" />
                </template>
                <template #volume
                  >{{ volumeOf(c) ? num(volumeOf(c)) : ''
                  }}<InFileBadge v-if="c.in_file" icon :volume="volumeOf(c)"
                /></template>
                <template #provider
                  ><ProviderName :id="providerOf(c)" data-test="chapter-provider"
                /></template>
                <template #format
                  ><FileFormat :format="c.download.format" :page-format="c.download.page_format"
                /></template>
                <template #size
                  ><span data-test="chapter-size"
                    ><SizeWithVersions
                      :size="c.download.size"
                      :all="withVersionsSize(c)"
                      :others="alternatives(c).length" /></span
                ></template>
                <template #downloaded><TimeText :at="c.download.downloaded" /></template>
                <template #read
                  ><ReadMark :reads="c.reads" :last="c.last_read" :reading="c.reading"
                /></template>
                <template #pages>{{ c.download.pages || '' }}</template>
                <template #versions>{{ alternatives(c).length || '' }}</template>
                <template #last_read><TimeText v-if="c.last_read" :at="c.last_read" /></template>
                <template #file
                  ><FileChip :path="c.download.path" :title="c.download.path">{{
                    baseName(c.download.path)
                  }}</FileChip></template
                >
              </ColumnCells>
              <RowTools>
                <template #info
                  ><button
                    v-if="st.allows('GET /v1/library/mangas/{id}/chapter-info')"
                    class="btn btn-sm btn-link py-0"
                    :title="t('library.chapters.info')"
                    data-test="chapter-info-button"
                    @click="infoOf = { c }"
                  >
                    <i class="bi bi-info-circle" /></button
                ></template>
                <template #read>
                  <button
                    class="btn btn-sm btn-link py-0"
                    :title="t('library.chapters.read')"
                    data-test="read-chapter"
                    :disabled="isGone(c)"
                    @click="read(c)"
                  >
                    <i class="bi bi-book" />
                  </button>
                  <template v-if="canMark">
                    <button
                      class="btn btn-sm btn-link py-0"
                      :title="
                        c.reads
                          ? t('library.chapters.mark_unread')
                          : t('library.chapters.mark_read')
                      "
                      data-test="mark-chapter"
                      :disabled="action.busy.value"
                      @click="
                        markChapters(chapter(c.download.volume, c.download.chapter), !!c.reads)
                      "
                    >
                      <i :class="c.reads ? 'bi bi-eye-slash' : 'bi bi-check2-circle'" />
                    </button>
                    <button
                      class="btn btn-sm btn-link py-0"
                      :title="t('library.chapters.mark_up_to', { n: num(c.download.chapter) })"
                      data-test="mark-up-to"
                      :disabled="action.busy.value"
                      @click="markChapters(`-${chapter(c.download.volume, c.download.chapter)}`)"
                    >
                      <i class="bi bi-check2-all" />
                    </button>
                  </template>
                </template>
                <template v-if="isGone(c)" #file>
                  <button
                    v-if="st.allows('POST /v1/library/delete')"
                    class="opens btn btn-sm btn-outline-secondary py-0"
                    data-test="use-version"
                    @click="useVersion(c)"
                  >
                    {{ t('library.versions.use_version') }}
                  </button>
                </template>
                <template v-else #file>
                  <button
                    v-if="st.allows('POST /v1/library/mangas/{id}/repack')"
                    class="opens btn btn-sm btn-link py-0"
                    :title="t('library.chapters.repack_row')"
                    data-test="repack-chapter"
                    @click="openRepack([c])"
                  >
                    <i class="bi bi-scissors" />
                  </button>
                  <a
                    class="btn btn-sm btn-link py-0"
                    :title="t('library.chapters.save')"
                    data-test="save-chapter"
                    :href="chapterFileURL(manga.id, c.download.path)"
                    ><i class="bi bi-file-earmark-arrow-down"
                  /></a>
                  <button
                    v-if="canFetch"
                    class="opens btn btn-sm btn-link py-0"
                    :title="t('library.chapters.fetch_row')"
                    data-test="fetch-version-chapter"
                    @click="openFetch([c])"
                  >
                    <i class="bi bi-layers" />
                  </button>
                </template>
                <template #delete
                  ><button
                    v-if="st.allows('POST /v1/library/delete')"
                    class="btn btn-sm btn-link text-danger py-0"
                    :title="t('library.chapters.delete')"
                    data-test="delete-chapter"
                    @click="deleteChapter(c)"
                  >
                    <i class="bi bi-trash" /></button
                ></template>
              </RowTools>
            </tr>
            <VersionRow
              v-for="(v, i) in c.missing ? [] : alternatives(c)"
              v-show="isOpen(c)"
              :id="`version-${v.id}`"
              :key="'v' + v.id"
              :last="i === alternatives(c).length - 1"
              :version="v"
              :versions="versionsOf(c)"
              :chapter="c"
              :manga="manga.id"
              :manga-title="manga.title"
              :select="canSelect"
              :cols="columns.shown.value"
              @info="infoOf = { c, version: v.id }"
              @repack="openRepack([c], v)"
              @compare="(a) => openCompare(v, a)"
            />
          </tbody>
        </table>
      </div>
      <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
    </section>
  </template>

  <ChapterInfoDialog
    :open="!!infoOf"
    :manga="id"
    :path="infoOf?.c.download.path ?? ''"
    :title="infoOf ? num(infoOf.c.download.chapter) : ''"
    :version="infoOf?.version"
    :manga-title="manga?.title"
    @close="infoOf = undefined"
    :can-fetch="canFetch"
    @compare="(v, base) => ((infoOf = undefined), openCompare(v, base))"
    :can-link="st.allows('POST /v1/library/mangas/{id}/origin')"
    @link="linkChapter(infoOf!.c)"
    @original="(from) => (openFetch([infoOf!.c], from), (infoOf = undefined))"
  />

  <HoldDialog
    :open="holdOpen"
    :title="manga?.title ?? ''"
    :manga="id"
    :hold="manga?.hold"
    :provider="needsProvider"
    :status="manga?.status"
    :coverage="watchCoverage"
    @close="holdOpen = false"
    @done="detail.load()"
  />

  <FormModal
    :title="
      t(
        manga?.sources.length
          ? 'library.title.change_provider_form'
          : 'library.title.link_provider_form',
        { title: moveName ?? '' }
      )
    "
    :open="moveOpen"
    size="medium"
    tall
    :submit-text="t('library.plan_submit')"
    :disabled="!move.provider || !move.manga_id"
    @close="moveOpen = false"
    @submit="planMove"
  >
    <HelpText class="mt-0 mb-2">{{ t('library.move_help') }}</HelpText>
    <ProviderMangaField v-model="move" :title="moveName" :current="currentSource" />
  </FormModal>

  <FormModal
    :title="t('library.title.retitle_form', { title: moveName ?? '' })"
    :open="retitleOpen"
    size="medium"
    tall
    :submit-text="t('library.plan_submit')"
    :disabled="!retitle.provider || !retitle.manga_id"
    @close="retitleOpen = false"
    @submit="planRetitle"
  >
    <HelpText class="mt-0 mb-2">{{ t('library.retitle_help') }}</HelpText>
    <ProviderMangaField
      v-model="retitle"
      :title="moveName"
      :current="currentSource"
      current-pickable
    />
  </FormModal>

  <RepackDialog
    :open="!!repackPaths.length"
    :manga="id"
    :title="manga?.title ?? ''"
    :paths="repackPaths"
    :label="repackLabel"
    :version="repackVersion"
    :left-out="repackLeftOut"
    @close="repackPaths = []"
    @queued="(_job, paths) => repackQueued(paths)"
  />
  <SetVolumeDialog
    :open="!!setVolumeOf"
    :manga="id"
    :chapters="setVolumeOf?.chapters ?? []"
    :now="setVolumeOf?.now"
    :download="canDownload ? downloadRefs : undefined"
    @close="setVolumeOf = undefined"
    @saved="volumeSet"
    @lookup="((setVolumeOf = undefined), (lookupFirst = true), (tab = 'volumes'))"
  />
  <MangaSettingsDialog
    v-if="manga"
    :open="settingsOpen"
    :title="moveName ?? ''"
    :actions="actions"
    @close="settingsOpen = false"
  >
    <template #provider>
      <SourceBadge
        v-for="s in manga.sources"
        :key="s.provider + s.manga_id"
        :source="s"
        :star="s.current && manga.sources.length > 1"
      />
      <span v-if="!manga.sources.length" class="text-secondary">{{
        t('library.badge.no_provider')
      }}</span>
    </template>
    <template #bindings
      ><MetaIDs
        :ids="metaBadges"
        :library="manga.id"
        :title="manga.title"
        :folder="manga.dir"
        unbound
    /></template>
    <template #watch>
      <WatchBadge v-for="w in detail.data.value?.watches" :id="w.id" :key="w.id" :watch="w" />
      <span v-if="!detail.data.value?.watches.length" class="text-secondary">{{
        t('library.settings.not_watched')
      }}</span>
      <span v-if="manga.hold" class="badge" :class="stateClass.hold">{{
        t('library.badge.on_hold', { hold: manga.hold })
      }}</span>
    </template>
    <template #folder
      ><FileChip :path="manga.library_path ?? manga.path" :title="manga.path"
    /></template>
    <template #processing>{{ processing.label.value }}</template>
  </MangaSettingsDialog>
  <ProcessingDialog
    :open="processingOpen"
    :manga="id"
    :title="manga?.title ?? ''"
    :paths="sorted.map((c) => c.download.path)"
    @close="processingOpen = false"
  />
  <CompareDialog
    v-if="compare"
    :open="!!compare"
    :manga="id"
    :path="compare.path"
    :left="compare.left"
    :right="compare.right"
    :versions="versionMap.get(compare.path)"
    :manga-title="manga?.title"
    @close="compare = undefined"
  />

  <VersionFetchDialog
    :open="fetchOpen"
    :manga="id"
    :title="manga?.title ?? ''"
    :provider="currentSource?.provider"
    :source-manga-id="currentSource?.manga_id"
    :paths="fetchPaths"
    :original="fetchOriginal"
    :missing="fetchMissing"
    :left-out="fetchLeftOut"
    :chapters="sorted.length"
    @close="fetchOpen = false"
  />

  <OriginDialog
    :open="originOpen"
    :manga="id"
    :title="manga?.title ?? ''"
    :provider="linkFrom?.provider ?? selectedProviders[0] ?? ''"
    :path="linkFrom?.path"
    :paths="linkFrom ? undefined : selectedChapters.map((c) => c.download.path)"
    :left-out="linkFrom ? '' : leftOut(notDownloaded)"
    @close="originOpen = false"
  />

  <FormModal
    :title="t('library.title.merge_form', { title: moveName ?? '' })"
    :open="mergeOpen"
    :submit-text="t('library.plan_submit')"
    :disabled="!mergeOther"
    size="medium"
    tall
    @close="mergeOpen = false"
    @submit="planMerge"
  >
    <SearchBar
      v-model="mergeQ"
      small
      live
      class="mb-2"
      :placeholder="t('library.merge_search')"
      data-test="merge-search"
    />
    <MangaChoices v-if="mergeQ.trim()" v-model="mergeOther" whole class="mb-2" :mangas="others" />
    <template v-else>
      <LoadState :loading="similar.loading.value" :error="similar.error.value" />
      <template v-if="similar.data.value">
        <div class="small text-secondary mb-1" data-test="merge-similar">
          {{ t(likely.length ? 'library.merge_suggested' : 'library.merge_no_suggested') }}
        </div>
        <MangaChoices v-model="mergeOther" whole class="mb-2" :mangas="likely" />
      </template>
      <ExpandLine v-if="others.length" class="mb-2" data-test="merge-others">
        <template #head
          ><span class="small">{{ t('library.merge_others') }}</span></template
        >
        <MangaChoices v-model="mergeOther" whole :mangas="others" />
        <p v-if="mergeRest > 0" class="small text-secondary mt-2 mb-0">
          {{ t('library.merge_more', { n: mergeRest }) }}
        </p>
      </ExpandLine>
    </template>
    <UnfoldBox :open="!!mergeOther">
      <div class="small text-secondary mb-1">{{ t('library.merge_keep') }}</div>
      <ChoiceBoxes v-model="mergeKeepThis" :choices="mergeSides" test="merge-keep" columns />
    </UnfoldBox>
  </FormModal>
</template>
