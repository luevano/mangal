<script setup lang="ts">
import FilterBox from '@/components/FilterBox.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import ProviderMangaField from '@/components/ProviderMangaField.vue'
import TimeText from '@/components/TimeText.vue'
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import GoToRow from '@/components/GoToRow.vue'
import client, { ok } from '@/api/client'
import type { CheckResponse, Watch } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import LiveLog from '@/components/LiveLog.vue'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import SortTh from '@/components/SortTh.vue'
import { usePager } from '@/composables/usePager'
import { useTable } from '@/composables/useTable'
import { useAction } from '@/composables/useAction'
import { num } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useWatches } from '@/stores/watches'
import { useProviders } from '@/stores/providers'
import ProviderName from '@/components/ProviderName.vue'
import PauseButton from '@/components/PauseButton.vue'
import WatchStates from '@/components/WatchStates.vue'

crumbs(() => [{ title: 'Watches' }])
const router = useRouter()
const watches = useWatches()
const action = useAction()
const st = useStatus()
// the text filter, in the query (the funnel's are the table's)
const filter = useQueryRef('q')

onMounted(() => watches.load())

const shown = computed(() => {
  const q = filter.value.toLowerCase()
  return watches.list.filter((w) => {
    return !q || w.title.toLowerCase().includes(q) || w.provider.includes(q)
  })
})

const providers = useProviders()
const providerName = providers.name
const table = useTable(shown, {
  title: { sort: (w) => w.title },
  provider: { sort: (w) => providerName(w.provider), filter: (w) => w.provider, label: providerName, provider: true },
  // a watch's states (one of watching/paused, and the problems it has)
  state: {
    filter: (w) => [w.enabled ? 'watching' : 'paused', ...(w.needs_relink || w.provider_missing ? ['needs a re-link'] : []), ...(w.last_error ? ['error'] : [])],
    all: () => ['watching', 'paused', 'needs a re-link', 'error']
  },
  last: { sort: (w) => w.last_downloaded },
  checked: { sort: (w) => w.last_checked },
  next: { sort: (w) => w.next_check }
}, '', false, 'title')
const pager = usePager(table.rows, 100)

function setEnabled(w: Watch, enabled: boolean) {
  action.run(() => ok(client.PATCH('/v1/watches/{id}', { params: { path: { id: w.id } }, body: { enabled } })), `${w.title} ${enabled ? 'resumed' : 'paused'}`).then(() => watches.load())
}

function check(ids: number[]) {
  action.run(() => ok(client.POST('/v1/check', { body: { ids } })), (res) => {
    const r = res as CheckResponse
    return `Check run ${r.run} started${r.busy?.length ? ` (busy: ${r.busy.join(', ')})` : ''}`
  })
}

const removing = ref<Watch>()
function remove() {
  const w = removing.value
  removing.value = undefined
  if (!w) return
  action.run(() => ok(client.DELETE('/v1/watches/{id}', { params: { path: { id: w.id } } })), `${w.title} isn't watched anymore`).then(() => watches.load())
}

const addOpen = ref(false)
const add = reactive({ provider: '', query: '', manga_id: '', from: '' })
function submitAdd() {
  addOpen.value = false
  const body: { provider: string; query?: string; manga_id?: string; from?: number } = { provider: add.provider }
  if (add.manga_id) body.manga_id = add.manga_id
  else body.query = add.query
  if (add.from !== '') body.from = Number(add.from)
  action.run(() => ok(client.POST('/v1/watches', { body })), (w) => `Watching ${w.title}`).then(() => watches.load())
}
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-center mb-3">
    <FilterBox v-model="filter" fields="title, provider" :table="table" :cols="[{ col: 'state', title: 'State' }, { col: 'provider', title: 'Provider' }]" />
    <span class="me-auto small text-secondary text-nowrap">{{ table.rows.value.length }} watches</span>
    <RouterLink class="btn btn-sm btn-outline-secondary" :to="{ name: 'runs' }">Check runs</RouterLink>
    <button v-if="st.allows('POST /v1/watches')" class="opens btn btn-sm btn-outline-primary" @click="addOpen = true">Add</button>
    <button v-if="st.allows('POST /v1/check')" class="btn btn-sm btn-primary" :disabled="action.busy.value" @click="check([])">Check all</button>
  </div>
  <LoadState :loading="!watches.loaded" :error="watches.error" :empty="watches.loaded && !shown.length" empty-text="No watches." />
  <table v-if="shown.length" class="table table-sm table-hover" data-test="watches-table">
    <thead>
      <tr>
        <SortTh :t="table" col="title">Title</SortTh>
        <SortTh :t="table" col="provider" class="d-none d-md-table-cell">Provider</SortTh>
        <SortTh :t="table" col="last">Last</SortTh>
        <SortTh :t="table" col="checked" class="d-none d-lg-table-cell">Checked</SortTh>
        <SortTh :t="table" col="next" class="d-none d-lg-table-cell">Next</SortTh>
        <th></th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow v-for="w in pager.items.value" :key="w.id" :to="{ name: 'watch', params: { id: w.id } }" :label="`${w.title}: go to the watch`" :class="{ 'text-secondary': !w.enabled }" data-test="watch-row">
        <td>
          {{ w.title }}
          <WatchStates :watch="w" />
        </td>
        <td class="d-none d-md-table-cell small"><ProviderName :id="w.provider" /></td>
        <td>{{ num(w.last_downloaded) }}</td>
        <td class="d-none d-lg-table-cell small"><TimeText :at="w.last_checked" /></td>
        <td class="d-none d-lg-table-cell small"><TimeText :at="w.next_check" /></td>
        <td class="text-end text-nowrap">
          <button v-if="st.allows('POST /v1/check')" class="btn btn-sm btn-link py-0" title="Check now" @click="check([w.id])"><i class="bi bi-arrow-repeat" /></button>
          <PauseButton v-if="!w.hold && st.allows('PATCH /v1/watches/{id}')" compact :paused="!w.enabled" @toggle="setEnabled(w, !w.enabled)" />
          <button v-if="w.library_manga" class="btn btn-sm btn-link py-0" title="Library manga" @click="router.push({ name: 'library-manga', params: { id: w.library_manga } })"><i class="bi bi-collection" /></button>
          <button v-if="st.allows('DELETE /v1/watches/{id}')" class="btn btn-sm btn-link text-danger py-0" title="Remove" @click="removing = w"><i class="bi bi-trash" /></button>
        </td>
      </GoToRow>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />

  <h6 class="mt-4">Live</h6>
  <LiveLog :events="watches.live" />

  <FormModal :title="`Remove the watch of ${removing?.title}?`" :open="!!removing" submit-text="Remove" @close="removing = undefined" @submit="remove">
    <p class="small mb-0">Its check history stays; the library isn't touched.</p>
  </FormModal>

  <FormModal title="Add a watch" :open="addOpen" submit-text="Add" :disabled="!add.provider || (!add.query && !add.manga_id)" @close="addOpen = false" @submit="submitAdd">
    <ProviderMangaField v-model="add" query-placeholder="title (exact match)" />
    <label class="form-label small mb-0">From chapter (the last one you have)</label>
    <input v-model="add.from" type="number" step="any" class="form-control form-control-sm" />
  </FormModal>
</template>
