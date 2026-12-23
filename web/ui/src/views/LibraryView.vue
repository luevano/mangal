<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import FilterBox from '@/components/FilterBox.vue'
import TickList from '@/components/TickList.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import { scanLibrary } from '@/composables/scan'
import SourceBadge from '@/components/SourceBadge.vue'
import CoverImg from '@/components/CoverImg.vue'
import PagerNav from '@/components/PagerNav.vue'
import HealthBadge from '@/components/HealthBadge.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import { computed, ref, watch } from 'vue'
import FoldBar, { type BarItem } from '@/components/FoldBar.vue'
import { usePinned } from '@/composables/usePinned'
import FolderNamesDialog from '@/components/FolderNamesDialog.vue'
import LayoutDialog from '@/components/LayoutDialog.vue'
import ColumnsMenu from '@/components/ColumnsMenu.vue'
import { useColumns } from '@/composables/useColumns'
import { RouterLink, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { operations } from '@/api/mangal'
import type { LibraryManga } from '@/api/schemas'
import { coverURL } from '@/api/urls'
import LoadState from '@/components/LoadState.vue'
import MetaIDs from '@/components/MetaIDs.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SortTh from '@/components/SortTh.vue'
import SizeWithVersions from '@/components/SizeWithVersions.vue'
import { publicationLabels } from '@/composables/format'
import TimeText from '@/components/TimeText.vue'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { useTable, type Table } from '@/composables/useTable'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { rewriteMetadata } from '@/composables/rewriteMetadata'
import { useSelection } from '@/composables/useSelection'
import { vClickNotSelect } from '@/composables/clickNotSelect'
import { useStatus, type Operation } from '@/stores/status'
import { useProviders } from '@/stores/providers'

const { t } = useI18n()
crumbs(() => [{ title: t('library.crumb') }])

const router = useRouter()
const changes = useChanges()
const jobs = useJobs()
const plan = usePlan()
const action = useAction()
const st = useStatus()

const pageSize = 100
// the filters and page, in the query
const q = useQueryRef('q')
const dupQuery = useQueryRef('duplicates')
const duplicates = computed({
  get: () => dupQuery.value === 'true',
  set: (v: boolean) => (dupQuery.value = v ? 'true' : '')
})
const offsetQuery = useQueryRef('offset')
const offset = computed({
  get: () => Number(offsetQuery.value || 0),
  set: (v: number) => (offsetQuery.value = v ? String(v) : '')
})

const filters = computed(() => ({
  q: q.value || undefined,
  duplicates: duplicates.value || undefined,
  limit: pageSize,
  offset: offset.value || undefined
}))

const providers = useProviders()
const providerName = providers.name
const statuses = Object.keys(publicationLabels)
// the server's true and false counts by the column's own values
const yesNo = (c: Record<string, number> | undefined, yes: string, no: string) =>
  c && { [yes]: c.true ?? 0, [no]: c.false ?? 0 }

// the server sorts and filters the whole library by the columns, and pages it
const table: Table<LibraryManga> = useTable(
  computed(() => data.value?.mangas),
  {
    title: { sort: (m) => m.title },
    chapters: { sort: (m) => m.chapters },
    latest: { sort: (m) => m.latest },
    last_download: { sort: (m) => m.last_download },
    size: { sort: (m) => m.size },
    start_date: { sort: (m) => m.start_date },
    end_date: { sort: (m) => m.end_date },
    status: {
      sort: (m) => m.status,
      filter: (m) => m.status ?? 'unknown',
      label: (s) => publicationLabels[s] ?? s,
      all: () => statuses,
      counts: () => data.value?.counts?.status
    },
    sources: {
      filter: (m) => m.sources?.map((s) => s.provider),
      label: providerName,
      all: () => data.value?.providers,
      counts: () => data.value?.counts?.sources,
      provider: true
    },
    // the server's watched=true/false: one of the two hidden
    watched: {
      filter: (m) => (m.watched ? 'watched' : 'not watched'),
      all: () => ['watched', 'not watched'],
      counts: () => yesNo(data.value?.counts?.watched, 'watched', 'not watched'),
      label: (v) =>
        t(v === 'watched' ? 'library.list.filter_watched' : 'library.list.filter_not_watched')
    },
    // the server's added=true/false, the same way
    added: {
      filter: (m) => (m.state === 'added' ? 'added' : 'with chapters'),
      all: () => ['added', 'with chapters'],
      counts: () => yesNo(data.value?.counts?.added, 'added', 'with chapters'),
      label: (v) =>
        t(v === 'added' ? 'library.list.filter_added' : 'library.list.filter_with_chapters')
    }
  },
  '',
  true,
  'title'
)
type LibrarySort = NonNullable<operations['listLibraryMangas']['parameters']['query']>['sort']
const params = computed(() => {
  const { sort, hide } = table.server.value
  const watched = hide.watched?.length === 1 ? hide.watched[0] === 'not watched' : undefined
  const added = hide.added?.length === 1 ? hide.added[0] === 'with chapters' : undefined
  return {
    ...filters.value,
    watched,
    added,
    sort: sort as LibrarySort,
    hide_status: hide.status,
    hide_provider: hide.sources
  }
})
watch(
  () => JSON.stringify(table.server.value),
  () => (offset.value = 0)
)

const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/mangas', { params: { query: params.value } })),
  [params, () => changes.version, () => jobs.finished]
)

// a new filter starts at the first page
watch([q, duplicates], () => (offset.value = 0))

function scan() {
  scanLibrary(action)
}

// the toolbar: a group per permission (its colour), folding into one menu when narrow
const canFolderNames = computed(
  () => st.allows('POST /v1/library/rename') && st.allows('PUT /v1/config/{key}')
)
const folderNames = ref(false)
const bar = computed(() =>
  (
    [
      {
        key: 'duplicates',
        label: t('library.list.bar.duplicates'),
        kind: 'page',
        to: { name: 'duplicates' },
        op: 'GET /v1/library/duplicates'
      },
      {
        key: 'trash',
        label: t('library.list.bar.trash'),
        kind: 'page',
        to: { name: 'trash' },
        op: 'GET /v1/library/trash'
      },
      {
        key: 'upgrade',
        label: t('library.list.bar.upgrade'),
        kind: 'page',
        to: { name: 'upgrade' },
        op: 'GET /v1/library/upgrade'
      },
      {
        key: 'ops',
        label: t('library.list.bar.ops'),
        kind: 'page',
        to: { name: 'ops' },
        op: 'GET /v1/ops'
      },
      {
        key: 'scan',
        label: t('library.list.bar.scan'),
        kind: 'change',
        run: scan,
        disabled: action.busy.value,
        op: 'POST /v1/library/scan'
      },
      {
        key: 'mark',
        label: t('library.list.bar.write_markers'),
        kind: 'change',
        opens: true,
        op: 'POST /v1/library/mark',
        run: () => planAll(t('library.list.plan.mark'), t('plan.verb.write'), '/library/mark')
      },
      {
        key: 'backups',
        label: t('library.list.bar.backups'),
        kind: 'change',
        opens: true,
        op: 'POST /v1/library/backups',
        run: () => planAll(t('library.list.plan.backups'), t('plan.verb.fill'), '/library/backups')
      },
      // the name template, its preview, the rename (folders and chapters)
      {
        key: 'folder-names-open',
        label: t('library.list.bar.rename'),
        kind: 'admin',
        opens: true,
        ok: canFolderNames.value,
        run: () => (folderNames.value = true)
      },
      {
        key: 'migrate',
        label: t('library.list.bar.migrate'),
        kind: 'admin',
        opens: true,
        op: 'POST /v1/library/migrate',
        run: () =>
          planAll(t('library.list.plan.migrate'), t('plan.verb.move_the_data'), '/library/migrate')
      }
    ] as (BarItem & { op?: Operation; ok?: boolean })[]
  ).filter((it) => (it.op ? st.allows(it.op) : it.ok))
)

// the columns, as the user set them
const columns = useColumns('library', [
  { id: 'cover', label: t('library.list.col.cover'), class: 'col-cover' },
  { id: 'title', label: t('library.list.col.title'), fixed: true },
  { id: 'chapters', label: t('library.list.col.chapters'), class: 'text-end col-fit' },
  { id: 'latest', label: t('library.list.col.latest'), class: 'text-end col-fit', optional: true },
  {
    id: 'last_download',
    label: t('library.list.col.last_download'),
    class: 'col-fit',
    optional: true
  },
  { id: 'size', label: t('library.list.col.size'), class: 'text-end col-fit', optional: true },
  { id: 'status', label: t('library.list.col.status'), class: 'd-none d-md-table-cell col-fit' },
  { id: 'start_date', label: t('library.list.col.start_date'), class: 'col-fit', optional: true },
  { id: 'end_date', label: t('library.list.col.end_date'), class: 'col-fit', optional: true },
  { id: 'sources', label: t('library.list.col.sources'), class: 'd-none d-lg-table-cell col-fit' },
  { id: 'ids', label: t('library.list.col.ids'), class: 'd-none d-lg-table-cell' },
  // the server's own paths: only for who has them (manage)
  {
    id: 'path',
    label: t('library.list.col.path'),
    class: 'small text-secondary col-path',
    optional: true,
    perm: 'GET /v1/library/duplicates'
  }
])
const head = ref<HTMLElement>()
usePinned(head, '--bar-h')

// the ticked mangas: what can be done to several at once
const canSelect = computed(() => st.allows('POST /v1/library/rewrite-metadata'))
const sel = useSelection(table.rows, (m) => m.id)
const selected = sel.selected
// the ticked mangas' files by volume
const layoutOpen = ref(false)

function planAll(title: string, verb: string, path: string, body: object = {}) {
  plan.open({ title, verb, run: change('POST', path, body) })
}
</script>

<template>
  <div ref="head" class="pinned-bar d-flex flex-wrap gap-2 align-items-center pb-3">
    <FilterBox
      v-model="q"
      :fields="t('library.list.filter_fields')"
      :table="table"
      :cols="[
        { col: 'status', title: t('library.list.col.status') },
        { col: 'sources', title: t('library.list.col.sources') },
        { col: 'watched', title: t('library.list.watched') },
        { col: 'added', title: t('library.list.added') }
      ]"
      :active="duplicates ? 1 : 0"
      class="narrowing"
      data-test="library-filter"
      @clear="duplicates = false"
    >
      <h6 class="dropdown-header px-0">{{ t('library.list.duplicates') }}</h6>
      <TickList
        :options="[{ value: 'only', label: t('library.list.only_duplicates') }]"
        :off="duplicates ? [] : ['only']"
        :all-none="false"
        @set="(off) => (duplicates = !off.includes('only'))"
      />
    </FilterBox>
    <!-- the count stays, the ticked mangas' actions after it (the header checkbox clears them); nowrap: the list doesn't move -->
    <span
      class="d-flex flex-nowrap align-items-center gap-2 small text-secondary text-nowrap"
      data-test="library-count"
    >
      <template v-if="data">{{ t('library.list.count', { n: data.total }) }}</template>
      <template v-if="selected.size">
        · {{ t('library.list.selected', { n: selected.size }) }}
        <button
          class="opens btn btn-sm btn-outline-primary py-0"
          data-test="rewrite-selected"
          :title="t('library.list.rewrite_tip')"
          @click="plan.open(rewriteMetadata([...selected] as number[]))"
        >
          {{ t('library.list.rewrite') }}
        </button>
        <button
          v-if="st.allows('POST /v1/library/layout')"
          class="opens btn btn-sm btn-outline-primary py-0"
          data-test="layout-selected"
          :title="t('library.list.layout_tip')"
          @click="layoutOpen = true"
        >
          {{ t('library.list.layout') }}
        </button>
      </template>
    </span>
    <!-- the actions on the right, folding into one menu as the page narrows -->
    <FoldBar :items="bar" class="fold-min" data-test="library-bar" />
  </div>
  <!-- outside the pinned bar: a sticky area keeps what's in it under the pinned tabs -->
  <LayoutDialog
    :open="layoutOpen"
    :mangas="[...selected] as number[]"
    :title="t('library.list.mangas_n', { n: selected.size }, selected.size)"
    @close="layoutOpen = false"
  />
  <FolderNamesDialog :open="folderNames" @close="folderNames = false" />

  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.mangas.length"
    :empty-text="t('library.list.none')"
  />

  <div class="phone-x-scroll">
    <table
      v-if="data?.mangas.length || table.filtering.value"
      class="table table-sm table-hover"
      data-test="library-table"
    >
      <thead class="pinned-head">
        <tr>
          <th v-if="canSelect" class="col-select">
            <SelectAllCheckbox :sel="sel" />
          </th>
          <SortTh
            v-for="c in columns.shown.value"
            :key="c.id"
            :t="table"
            :col="c.id"
            :columns="columns"
            :class="c.class"
          >
            {{ c.id === 'cover' ? '' : c.label }}
          </SortTh>
          <!-- its own column: there whichever columns the screen's width hides -->
          <th class="col-fit text-end"><ColumnsMenu :cols="columns" /></th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="m in table.rows.value"
          :key="m.id"
          v-click-not-select
          class="clickable"
          :class="{ 'table-active': selected.has(m.id) }"
          @click="router.push({ name: 'library-manga', params: { id: m.id } })"
        >
          <td v-if="canSelect" @click.stop>
            <input
              class="form-check-input"
              type="checkbox"
              data-test="select-manga"
              :checked="sel.has(m)"
              @change="sel.toggle(m)"
            />
          </td>
          <template v-for="c in columns.shown.value" :key="c.id">
            <td v-if="c.id === 'cover'"><CoverImg size="thumb" :src="coverURL(m.id)" /></td>
            <td v-else-if="c.id === 'title'" class="text-break">
              <RouterLink
                :to="{ name: 'library-manga', params: { id: m.id } }"
                class="text-decoration-none"
                @click.stop
                >{{ m.title }}</RouterLink
              >
              <WatchBadge v-if="m.watched" class="ms-1" />
              <HealthBadge :manga="m.id" class="ms-1" @click.stop />
              <span
                v-if="m.state === 'added'"
                class="badge text-bg-info ms-1"
                :title="t('library.list.added_tip')"
                data-test="added-badge"
                >{{ t('library.list.filter_added') }}</span
              >
              <div v-if="m.dir && m.dir !== m.title" class="small text-secondary">{{ m.dir }}</div>
            </td>
            <td v-else-if="c.id === 'chapters'" class="text-end">{{ m.chapters }}</td>
            <td v-else-if="c.id === 'latest'" class="text-end">{{ m.latest }}</td>
            <td v-else-if="c.id === 'last_download'" class="text-nowrap small">
              <TimeText :at="m.last_download" />
            </td>
            <td v-else-if="c.id === 'size'" class="text-end text-nowrap small">
              <SizeWithVersions :size="m.size" :all="m.size_with_versions" />
            </td>
            <td v-else-if="c.id === 'start_date' || c.id === 'end_date'" class="text-nowrap small">
              {{ m[c.id] }}
            </td>
            <td v-else-if="c.id === 'path'" :class="c.class" :title="m.path">
              <span>{{ m.library_path ?? m.path }}</span>
            </td>
            <td v-else-if="c.id === 'status'" :class="c.class">
              <PublicationBadge :status="m.status" />
            </td>
            <!-- menus: their clicks don't open the manga -->
            <td v-else-if="c.id === 'sources'" :class="c.class" @click.stop>
              <SourceBadge
                v-for="s in m.sources"
                :key="s.provider + s.manga_id"
                class="me-1"
                :source="s"
                :star="s.current && m.sources.length > 1"
                :manga="m.id"
              />
            </td>
            <td v-else-if="c.id === 'ids'" :class="c.class" @click.stop>
              <MetaIDs
                :ids="m.metadata_ids"
                :library="m.id"
                :title="m.title"
                :folder="m.dir"
                unbound
                compact
              />
            </td>
          </template>
          <td />
        </tr>
      </tbody>
    </table>
  </div>

  <PagerNav v-if="data" v-model="offset" :total="data.total" :size="pageSize" />
</template>

<style scoped>
/* a path on one line, cut (whole on hover): never broken letter by letter in a narrow column */
.col-path {
  min-width: 10rem;
  max-width: 24rem;
}
.col-path > span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* the filter box narrows before the bar wraps: a selection's count and actions don't move the list */
.narrowing {
  flex: 1 1 10rem;
  max-width: 22rem;
}
/* room for the Tools menu at least: below that the bar wraps rather than overlap */
.fold-min {
  min-width: 5rem;
}
</style>
