<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Provider, ProvidersUpdate } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import ProviderFilter from '@/components/ProviderFilter.vue'
import SearchBar from '@/components/SearchBar.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useProviders } from '@/stores/providers'
import { useSearchPicks } from '@/stores/searchPicks'

crumbs(() => [{ title: 'Providers' }])
const router = useRouter()
const action = useAction()
const st = useStatus()
const { data, loading, error, load } = useLoad(() => ok(client.GET('/v1/providers')))
const update = ref<ProvidersUpdate>()

function sites(p: Provider): string[] {
  return [p.website ?? '', ...(p.mirrors ?? [])].filter(Boolean)
}

// prefer sets the provider's preferred website (the TUI's mirrors screen)
function prefer(p: Provider, mirror: string) {
  action
    .run(() => ok(client.PUT('/v1/providers/{provider}/mirror', { params: { path: { provider: p.id } }, body: { mirror } })), `${p.name} prefers ${mirror}`)
    .then(() => load())
}

function updateAll() {
  action
    .run(() => ok(client.POST('/v1/providers/update')), (u) => `${u.providers.filter((x) => x.status === 'updated').length} providers updated`)
    .then((u) => {
      if (u) update.value = u
      load()
      useProviders().reload()
    })
}
// the search asks the providers switched on here (the same picks as the search page's)
const searchKey = 'mangal.search.providers'
const picks = useSearchPicks()
const q = ref('')
const ids = () => (data.value ?? []).map((p) => p.id)
// one provider's search, from its card
const queries = ref<Record<string, string>>({})
</script>

<template>
  <SearchBar v-model="q" narrow placeholder="search the providers switched on" @submit="(s) => router.push({ name: 'multi-search', query: { q: s } })">
    <ProviderFilter :storage-key="searchKey" />
    <span class="me-auto" />
    <button v-if="st.allows('POST /v1/providers/update')" class="btn btn-sm btn-outline-primary" :disabled="action.busy.value" title="git pull of each installed provider (installing one is mangal providers add)" data-test="update-providers" @click="updateAll">
      <span v-if="action.busy.value" class="spinner-border spinner-border-sm me-1" />Update providers
    </button>
  </SearchBar>
  <div v-if="update" class="alert alert-light small py-2" data-test="update-result">
    <button type="button" class="btn-close float-end" aria-label="Close" @click="update = undefined" />
    <div v-for="u in update.providers" :key="u.dir">
      <span class="fw-semibold">{{ u.dir }}</span>: {{ u.status }}<span v-if="u.error" class="text-danger"> ({{ u.error }})</span>
    </div>
    <div v-for="pr in update.problems ?? []" :key="pr" class="text-warning">{{ pr }}</div>
  </div>
  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.length" empty-text="No providers installed (mangal providers add)." />
  <div class="row g-2">
    <div v-for="p in data ?? []" :key="p.id" class="col-12 col-md-6 col-xl-4">
      <div class="card h-100" :class="{ 'opacity-75': !picks.isOn(searchKey, p.id) }" data-test="provider">
        <div class="card-body">
          <div class="d-flex align-items-start gap-2">
            <h6 class="card-title mb-0 me-auto"><SiteIcon :provider="p.id" class="me-1" />{{ p.name }} <small class="text-secondary">{{ p.version }}</small></h6>
            <div class="form-check form-switch form-check-reverse mb-0 text-nowrap" :title="picks.isOn(searchKey, p.id) ? 'In the search of every provider (top): switch off to leave it out (this browser)' : 'Left out of the search of every provider (this browser)'">
              <input :id="`searched-${p.id}`" class="form-check-input" type="checkbox" role="switch" :checked="picks.isOn(searchKey, p.id)" :data-test="`searched-${p.id}`" @change="picks.toggle(searchKey, p.id, ids())" />
              <label class="form-check-label small text-secondary" :for="`searched-${p.id}`">in multi-search</label>
            </div>
          </div>
          <div class="small text-secondary mb-2">{{ p.id }}<span v-if="p.description"> · {{ p.description }}</span></div>
          <div v-if="p.mirrors?.length" class="input-group input-group-sm mb-2" title="the preferred website, the others are tried when it's down">
            <span class="input-group-text">site</span>
            <select class="form-select" :value="p.preferred" :disabled="!st.allows('PUT /v1/providers/{provider}/mirror')" :data-test="`mirror-${p.id}`" @change="prefer(p, ($event.target as HTMLSelectElement).value)">
              <option v-for="site in sites(p)" :key="site" :value="site">{{ site }}{{ site === p.website ? ' (website)' : '' }}</option>
            </select>
          </div>
          <SearchBar v-model="queries[p.id]" small :placeholder="`search ${p.name}`" :data-test="`search-${p.id}`" @submit="(s) => router.push({ name: 'search', params: { provider: p.id }, query: { q: s } })" />
        </div>
      </div>
    </div>
  </div>
</template>
