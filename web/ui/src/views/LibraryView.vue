<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { operations } from '@/api/mangal'
import type { LibraryManga } from '@/api/schemas'
import { coverURL } from '@/api/urls'
import LoadState from '@/components/LoadState.vue'
import MetaIDs from '@/components/MetaIDs.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SiteIcon from '@/components/SiteIcon.vue'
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

const route = useRoute()
const router = useRouter()
const changes = useChanges()
const jobs = useJobs()
const plan = usePlan()
const action = useAction()
const st = useStatus()

const pageSize = 100
const q = ref(String(route.query.q ?? ''))
const status = ref(String(route.query.status ?? ''))
const provider = ref(String(route.query.provider ?? ''))
const watched = ref(String(route.query.watched ?? ''))
const duplicates = ref(route.query.duplicates === 'true')
const offset = ref(Number(route.query.offset ?? 0))

const filters = computed(() => ({
  q: q.value || undefined,
  status: status.value || undefined,
  provider: provider.value || undefined,
  watched: watched.value === '' ? undefined : watched.value === 'true',
  duplicates: duplicates.value || undefined,
  limit: pageSize,
  offset: offset.value || undefined
}))

watch(filters, (f) => {
  // the table's sort and column filters stay
  const query: Record<string, string | (string | null)[] | null> = {}
  for (const [k, v] of Object.entries(route.query)) if (!(k in f)) query[k] = v
  for (const [k, v] of Object.entries(f)) if (v !== undefined && k !== 'limit') query[k] = String(v)
  router.replace({ query })
})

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
  action.run(() => ok(client.POST('/v1/library/scan', { body: { statuses: true } })), (j) => `Scan queued (job ${j.id})`)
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
    <div v-if="st.can('manage')" class="btn-group btn-group-sm">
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
        <th style="width: 56px"></th>
        <SortTh :t="table" col="title">Title</SortTh>
        <SortTh :t="table" col="chapters" class="text-end">Chapters</SortTh>
        <SortTh :t="table" col="status" class="d-none d-md-table-cell">Status</SortTh>
        <SortTh :t="table" col="sources" class="d-none d-lg-table-cell">Sources</SortTh>
        <th class="d-none d-lg-table-cell">Ids</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="m in table.rows.value" :key="m.id" class="clickable" @click="router.push({ name: 'library-manga', params: { id: m.id } })">
        <td><img :src="coverURL(m.id)" class="cover-thumb" loading="lazy" alt="" @error="($event.target as HTMLImageElement).style.visibility = 'hidden'" /></td>
        <td>
          <RouterLink :to="{ name: 'library-manga', params: { id: m.id } }" class="text-decoration-none" @click.stop>{{ m.title }}</RouterLink>
          <i v-if="m.watched" class="bi bi-eye ms-1 text-info" title="watched" />
          <div v-if="m.dir && m.dir !== m.title" class="small text-secondary">{{ m.dir }}</div>
        </td>
        <td class="text-end">{{ m.chapters }}</td>
        <td class="d-none d-md-table-cell"><PublicationBadge :status="m.status" /></td>
        <td class="d-none d-lg-table-cell small">
          <span v-for="s in m.sources" :key="s.provider + s.manga_id" class="badge me-1" :class="[s.current ? 'text-bg-primary' : 'text-bg-dark', { 'opacity-50': providers.offReason(s.provider) }]" :title="providers.offReason(s.provider) ? `${s.provider}: ${providers.offReason(s.provider)}` : s.provider"><SiteIcon :provider="s.provider" /> {{ providerName(s.provider) }}</span>
        </td>
        <td class="d-none d-lg-table-cell"><MetaIDs :ids="m.metadata_ids" /></td>
      </tr>
    </tbody>
  </table>

  <nav v-if="data && data.total > pageSize" class="d-flex gap-2 align-items-center">
    <button class="btn btn-sm btn-outline-secondary" :disabled="offset === 0" @click="offset = Math.max(0, offset - pageSize)">‹ prev</button>
    <span class="small">{{ offset + 1 }}–{{ Math.min(offset + pageSize, data.total) }} of {{ data.total }}</span>
    <button class="btn btn-sm btn-outline-secondary" :disabled="offset + pageSize >= data.total" @click="offset += pageSize">next ›</button>
  </nav>
</template>
