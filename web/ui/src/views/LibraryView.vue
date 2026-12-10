<script setup lang="ts">
import FilterBox from '@/components/FilterBox.vue'
import TickList from '@/components/TickList.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import { scanLibrary } from '@/composables/scan'
import SourceBadge from '@/components/SourceBadge.vue'
import CoverImg from '@/components/CoverImg.vue'
import PagerNav from '@/components/PagerNav.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import { computed, ref, watch } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import FolderNamesDialog from '@/components/FolderNamesDialog.vue'
import ColumnsMenu from '@/components/ColumnsMenu.vue'
import { useColumns } from '@/composables/useColumns'
import { renameAll } from '@/composables/renames'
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
import { publicationLabels } from '@/composables/format'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { useTable, type Table } from '@/composables/useTable'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import { useProviders } from '@/stores/providers'

crumbs(() => [{ title: 'Library' }])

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
const duplicates = computed({ get: () => dupQuery.value === 'true', set: (v: boolean) => (dupQuery.value = v ? 'true' : '') })
const offsetQuery = useQueryRef('offset')
const offset = computed({ get: () => Number(offsetQuery.value || 0), set: (v: number) => (offsetQuery.value = v ? String(v) : '') })

const filters = computed(() => ({
  q: q.value || undefined,
  duplicates: duplicates.value || undefined,
  limit: pageSize,
  offset: offset.value || undefined
}))

const providers = useProviders()
const providerName = providers.name
const statuses = Object.keys(publicationLabels)

// the server sorts and filters the whole library by the columns, and pages it
const table: Table<LibraryManga> = useTable(
  computed(() => data.value?.mangas),
  {
    title: { sort: (m) => m.title },
    chapters: { sort: (m) => m.chapters },
    status: { sort: (m) => m.status, filter: (m) => m.status ?? 'unknown', label: (s) => publicationLabels[s] ?? s, all: () => statuses },
    sources: { filter: (m) => m.sources?.map((s) => s.provider), label: providerName, all: () => data.value?.providers, provider: true },
    // the server's watched=true/false: one of the two hidden
    watched: { filter: (m) => (m.watched ? 'watched' : 'not watched'), all: () => ['watched', 'not watched'] }
  },
  '',
  true,
  'title'
)
type LibrarySort = NonNullable<operations['listLibraryMangas']['parameters']['query']>['sort']
const params = computed(() => {
  const { sort, hide } = table.server.value
  const watched = hide.watched?.length === 1 ? hide.watched[0] === 'not watched' : undefined
  return { ...filters.value, watched, sort: sort as LibrarySort, hide_status: hide.status, hide_provider: hide.sources }
})
watch(() => JSON.stringify(table.server.value), () => (offset.value = 0))

const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/mangas', { params: { query: params.value } })),
  [params, () => changes.version, () => jobs.finished]
)

// a new filter starts at the first page
watch([q, duplicates], () => (offset.value = 0))

function scan() {
  scanLibrary(action)
}

// the toolbar's groups, by permission
const pages = computed(() =>
  (
    [
      ['duplicates', 'Duplicates', 'GET /v1/library/duplicates'],
      ['trash', 'Trash', 'GET /v1/library/trash'],
      ['upgrade', 'Upgrade', 'GET /v1/library/upgrade'],
      ['ops', 'Operations', 'GET /v1/ops']
    ] as const
  )
    .filter(([, , op]) => st.allows(op))
    .map(([to, label]) => ({ to, label }))
)
const canScan = computed(() => st.allows('POST /v1/library/scan'))
const canMark = computed(() => st.allows('POST /v1/library/mark'))
const canBackups = computed(() => st.allows('POST /v1/library/backups'))
const canRename = computed(() => st.allows('POST /v1/library/rename'))
const canMigrate = computed(() => st.allows('POST /v1/library/migrate'))
const canFolderNames = computed(() => canRename.value && st.allows('PUT /v1/config/{key}'))
const folderNames = ref(false)

// the columns, as the user set them
const columns = useColumns('library', [
  { id: 'cover', label: 'Cover', class: 'col-cover' },
  { id: 'title', label: 'Title', fixed: true },
  { id: 'chapters', label: 'Chapters', class: 'text-end' },
  { id: 'status', label: 'Status', class: 'd-none d-md-table-cell' },
  { id: 'sources', label: 'Sources', class: 'd-none d-lg-table-cell' },
  { id: 'ids', label: 'Ids', class: 'd-none d-lg-table-cell' }
])

function planAll(title: string, verb: string, path: string, body: object = {}) {
  plan.open({ title, verb, run: change('POST', path, body) })
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center mb-3">
    <FilterBox
      v-model="q"
      fields="title, folder, source"
      :table="table"
      :cols="[{ col: 'status', title: 'Status' }, { col: 'sources', title: 'Sources' }, { col: 'watched', title: 'Watched' }]"
      :active="duplicates ? 1 : 0"
      data-test="library-filter"
      @clear="duplicates = false"
    >
      <h6 class="dropdown-header px-0">Duplicates</h6>
      <TickList :options="[{ value: 'only', label: 'only the duplicates' }]" :off="duplicates ? [] : ['only']" :all-none="false" @set="(off) => (duplicates = !off.includes('only'))" />
    </FilterBox>
    <span class="small text-secondary text-nowrap"><template v-if="data">{{ data.total }} manga</template></span>
    <!-- the actions stay together, on the right (below the filters when they don't fit) -->
    <!-- a group per permission (its colour): pages to look at (manage), changes (manage),
         admin changes; the rest of each under its More -->
    <div class="d-flex flex-wrap gap-2 ms-auto">
      <div v-if="pages.length" class="btn-group btn-group-sm" data-test="library-pages">
        <RouterLink v-for="p in pages.slice(0, 2)" :key="p.to" class="btn btn-outline-secondary" :to="{ name: p.to }" :data-test="p.to">{{ p.label }}</RouterLink>
        <DropMenu v-if="pages.length > 2" toggle-class="btn btn-sm btn-outline-secondary rounded-start-0" label="More" align="end">
          <RouterLink v-for="p in pages.slice(2)" :key="p.to" class="dropdown-item" :to="{ name: p.to }" :data-test="p.to">{{ p.label }}</RouterLink>
        </DropMenu>
      </div>
      <div v-if="canScan || canMark || canBackups" class="btn-group btn-group-sm" data-test="library-changes">
        <button v-if="canScan" class="btn btn-outline-primary" :disabled="action.busy.value" data-test="scan" @click="scan">Scan</button>
        <button v-if="canMark" class="opens btn btn-outline-primary" @click="planAll('Write the markers of the folders without one', 'Write', '/library/mark')">Write markers</button>
        <DropMenu v-if="canBackups" toggle-class="btn btn-sm btn-outline-primary rounded-start-0" label="More" align="end">
          <button class="opens dropdown-item" @click="planAll('Fill the backup links', 'Fill', '/library/backups')">Backups</button>
        </DropMenu>
      </div>
      <div v-if="canRename || canMigrate" class="btn-group btn-group-sm" data-test="library-admin">
        <button v-if="canFolderNames" class="opens btn btn-outline-admin" data-test="folder-names-open" @click="folderNames = true">Folder names</button>
        <DropMenu toggle-class="btn btn-sm btn-outline-admin" :class="{ 'rounded-start-0': canFolderNames }" :label="canFolderNames ? 'More' : 'Admin'" align="end">
          <button v-if="canRename" class="opens dropdown-item" @click="renameAll">Rename folders and chapters</button>
          <button v-if="canMigrate" class="opens dropdown-item" @click="planAll('Migrate old provider ids and folder tags', 'Migrate', '/library/migrate')">Migrate old ids</button>
        </DropMenu>
      </div>
    </div>
    <FolderNamesDialog :open="folderNames" @close="folderNames = false" />
  </div>


  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.mangas.length" empty-text="No mangas match." />

  <table v-if="data?.mangas.length || table.filtering.value" class="table table-sm table-hover" data-test="library-table">
    <thead>
      <tr>
        <SortTh v-for="(c, i) in columns.shown.value" :key="c.id" :t="table" :col="c.id" :columns="columns" :class="c.class">
          {{ c.id === 'cover' ? '' : c.label }}
          <template v-if="i === columns.shown.value.length - 1" #end><ColumnsMenu class="float-end ms-2" :cols="columns" /></template>
        </SortTh>
      </tr>
    </thead>
    <tbody>
      <tr v-for="m in table.rows.value" :key="m.id" class="clickable" @click="router.push({ name: 'library-manga', params: { id: m.id } })">
        <template v-for="c in columns.shown.value" :key="c.id">
          <td v-if="c.id === 'cover'"><CoverImg size="thumb" :src="coverURL(m.id)" /></td>
          <td v-else-if="c.id === 'title'" class="text-break">
            <RouterLink :to="{ name: 'library-manga', params: { id: m.id } }" class="text-decoration-none" @click.stop>{{ m.title }}</RouterLink>
            <WatchBadge v-if="m.watched" class="ms-1" />
            <div v-if="m.dir && m.dir !== m.title" class="small text-secondary">{{ m.dir }}</div>
          </td>
          <td v-else-if="c.id === 'chapters'" class="text-end">{{ m.chapters }}</td>
          <td v-else-if="c.id === 'status'" :class="c.class"><PublicationBadge :status="m.status" /></td>
          <!-- menus: their clicks don't open the manga -->
          <td v-else-if="c.id === 'sources'" class="small" :class="c.class" @click.stop>
            <SourceBadge v-for="s in m.sources" :key="s.provider + s.manga_id" class="me-1" :source="s" :star="s.current && m.sources.length > 1" :manga="m.id" />
          </td>
          <td v-else-if="c.id === 'ids'" :class="c.class" @click.stop><MetaIDs :ids="m.metadata_ids" :library="m.id" :title="m.title" :folder="m.dir" unbound compact /></td>
        </template>
      </tr>
    </tbody>
  </table>

  <PagerNav v-if="data" v-model="offset" :total="data.total" :size="pageSize" />
</template>
