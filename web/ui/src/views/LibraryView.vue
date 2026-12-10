<script setup lang="ts">
import { useQueryRef } from '@/composables/useQueryRef'
import { scanLibrary } from '@/composables/scan'
import SourceBadge from '@/components/SourceBadge.vue'
import CoverImg from '@/components/CoverImg.vue'
import PagerNav from '@/components/PagerNav.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import { computed, watch } from 'vue'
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
const status = useQueryRef('status')
const provider = useQueryRef('provider')
const watched = useQueryRef('watched')
const dupQuery = useQueryRef('duplicates')
const duplicates = computed({ get: () => dupQuery.value === 'true', set: (v: boolean) => (dupQuery.value = v ? 'true' : '') })
const offsetQuery = useQueryRef('offset')
const offset = computed({ get: () => Number(offsetQuery.value || 0), set: (v: number) => (offsetQuery.value = v ? String(v) : '') })

const filters = computed(() => ({
  q: q.value || undefined,
  status: status.value || undefined,
  provider: provider.value || undefined,
  watched: watched.value === '' ? undefined : watched.value === 'true',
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
    sources: { filter: (m) => m.sources?.map((s) => s.provider), label: providerName, all: () => data.value?.providers }
  },
  '',
  true,
  'title'
)
type LibrarySort = NonNullable<operations['listLibraryMangas']['parameters']['query']>['sort']
const params = computed(() => {
  const { sort, hide } = table.server.value
  return { ...filters.value, provider: provider.value ? [provider.value] : undefined, sort: sort as LibrarySort, hide_status: hide.status, hide_provider: hide.sources }
})
watch(() => JSON.stringify(table.server.value), () => (offset.value = 0))

const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/mangas', { params: { query: params.value } })),
  [params, () => changes.version, () => jobs.finished]
)

function setFilter() {
  offset.value = 0
}

function scan() {
  scanLibrary(action)
}

function planAll(title: string, verb: string, path: string, body: object = {}) {
  plan.open({ title, verb, run: change('POST', path, body) })
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center mb-3">
    <span class="me-auto small text-secondary"><template v-if="data">{{ data.total }} manga</template></span>
    <RouterLink v-if="st.allows('GET /v1/library/duplicates')" class="btn btn-sm btn-outline-secondary" :to="{ name: 'duplicates' }">Duplicates</RouterLink>
    <RouterLink v-if="st.allows('GET /v1/library/trash')" class="btn btn-sm btn-outline-secondary" :to="{ name: 'trash' }">Trash</RouterLink>
    <RouterLink v-if="st.allows('GET /v1/library/upgrade')" class="btn btn-sm btn-outline-secondary" :to="{ name: 'upgrade' }" data-test="upgrade">Upgrade</RouterLink>
    <RouterLink v-if="st.allows('GET /v1/ops')" class="btn btn-sm btn-outline-secondary" :to="{ name: 'ops' }">Operations</RouterLink>
    <div class="btn-group btn-group-sm">
      <button v-if="st.allows('POST /v1/library/scan')" class="btn btn-outline-primary" :disabled="action.busy.value" data-test="scan" @click="scan">Scan</button>
      <button v-if="st.allows('POST /v1/library/rename')" class="opens btn btn-outline-primary" @click="planAll('Rename folders and chapters', 'Rename', '/library/rename', { chapters: true })">Rename</button>
      <button v-if="st.allows('POST /v1/library/mark')" class="opens btn btn-outline-primary" @click="planAll('Write the markers of the folders without one', 'Write', '/library/mark')">Write markers</button>
      <button v-if="st.allows('POST /v1/library/backups')" class="opens btn btn-outline-primary" @click="planAll('Fill the backup links', 'Fill', '/library/backups')">Backups</button>
      <button v-if="st.allows('POST /v1/library/migrate')" class="opens btn btn-outline-primary" @click="planAll('Migrate old provider ids', 'Migrate', '/library/migrate')">Migrate</button>
    </div>
  </div>

  <form class="row g-2 mb-3" @submit.prevent>
    <div class="col-12 col-md-4">
      <input v-model.trim="q" class="form-control form-control-sm" placeholder="filter (title, folder, source)" data-test="library-filter" @input="setFilter" />
    </div>
    <div class="col-6 col-md-2">
      <select v-model="status" class="form-select form-select-sm" @change="setFilter">
        <option value="">any status</option>
        <option v-for="s in statuses" :key="s" :value="s">{{ publicationLabels[s] }}</option>
      </select>
    </div>
    <div class="col-6 col-md-2">
      <select v-model="provider" class="form-select form-select-sm" @change="setFilter">
        <option value="">any provider</option>
        <option v-for="p in providers.list" :key="p.id" :value="p.id">{{ p.name }}</option>
      </select>
    </div>
    <div class="col-6 col-md-2">
      <select v-model="watched" class="form-select form-select-sm" @change="setFilter">
        <option value="">watched or not</option>
        <option value="true">watched</option>
        <option value="false">not watched</option>
      </select>
    </div>
    <div class="col-6 col-md-2 d-flex align-items-center">
      <div class="form-check form-switch mb-0">
        <input id="dups" v-model="duplicates" class="form-check-input" type="checkbox" @change="setFilter" />
        <label class="form-check-label small" for="dups">duplicates</label>
      </div>
    </div>
  </form>

  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.mangas.length" empty-text="No mangas match." />

  <table v-if="data?.mangas.length || table.filtering.value" class="table table-sm table-hover" data-test="library-table">
    <thead>
      <tr>
        <th class="col-cover"></th>
        <SortTh :t="table" col="title">Title</SortTh>
        <SortTh :t="table" col="chapters" class="text-end">Chapters</SortTh>
        <SortTh :t="table" col="status" class="d-none d-md-table-cell">Status</SortTh>
        <SortTh :t="table" col="sources" class="d-none d-lg-table-cell">Sources</SortTh>
        <th class="d-none d-lg-table-cell">Ids</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="m in table.rows.value" :key="m.id" class="clickable" @click="router.push({ name: 'library-manga', params: { id: m.id } })">
        <td><CoverImg size="thumb" :src="coverURL(m.id)" /></td>
        <td>
          <RouterLink :to="{ name: 'library-manga', params: { id: m.id } }" class="text-decoration-none" @click.stop>{{ m.title }}</RouterLink>
          <WatchBadge v-if="m.watched" class="ms-1" />
          <div v-if="m.dir && m.dir !== m.title" class="small text-secondary">{{ m.dir }}</div>
        </td>
        <td class="text-end">{{ m.chapters }}</td>
        <td class="d-none d-md-table-cell"><PublicationBadge :status="m.status" /></td>
        <!-- menus: their clicks don't open the manga -->
        <td class="d-none d-lg-table-cell small" @click.stop>
          <SourceBadge v-for="s in m.sources" :key="s.provider + s.manga_id" class="me-1" :source="s" :star="s.current && m.sources.length > 1">
            <h6 class="dropdown-header user-select-all">{{ s.manga_id }}</h6>
            <a v-if="s.url && !s.gone" class="dropdown-item" :href="s.url" target="_blank" rel="noopener noreferrer"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ providers.name(s.provider) }}</a>
            <RouterLink v-if="!providers.offReason(s.provider)" class="dropdown-item" :to="{ name: 'provider-manga', params: { provider: s.provider, manga: s.manga_id } }"><i class="bi bi-broadcast me-2" />View live in mangal</RouterLink>
          </SourceBadge>
        </td>
        <td class="d-none d-lg-table-cell" @click.stop><MetaIDs :ids="m.metadata_ids" /></td>
      </tr>
    </tbody>
  </table>

  <PagerNav v-if="data" v-model="offset" :total="data.total" :size="pageSize" />
</template>
