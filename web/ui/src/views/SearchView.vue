<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { imageURL } from '@/api/urls'
import LoadState from '@/components/LoadState.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import PagerNav from '@/components/PagerNav.vue'
import SearchBar from '@/components/SearchBar.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useProviders } from '@/stores/providers'
import ProviderDisabled from '@/components/ProviderDisabled.vue'

const route = useRoute()
const router = useRouter()
const providers = useProviders()
// several providers at once (the multi-search route), else the route's provider: its
// whole answer (a multi-search's "show all", back returns to it)
const multi = computed(() => route.name === 'multi-search')
const provider = computed(() => String(route.params.provider))
const q = computed(() => String(route.query.q ?? ''))
const input = ref(q.value)
// covers that failed to load show the placeholder
const broken = reactive(new Set<string>())

const quoted = () => (q.value ? `“${q.value}”` : 'Search')
crumbs(
  () => (multi.value ? [{ title: 'Providers', to: { name: 'providers' } }, { title: quoted() }] : [{ title: 'Providers', to: { name: 'providers' } }, { title: `${providers.name(provider.value)}: ${quoted()}` }]),
  { 'multi-search': 1 }
)

const { data, loading, error, load } = useLoad(
  () => (q.value && !multi.value ? ok(client.GET('/v1/providers/{provider}/search', { params: { path: { provider: provider.value }, query: { q: q.value } } })) : Promise.resolve([])),
  [provider, q]
)
const pager = usePager(data, 60)
function open(id: string, p = provider.value) {
  router.push({ name: 'provider-manga', params: { provider: p, manga: id } })
}
</script>

<template>
  <MultiSearch
    v-if="multi"
    storage-key="mangal.search.providers"
    :query="q"
    expand
    @search="(s) => router.replace({ query: { q: s } })"
    @pick="(p, m) => open(m.id, p)"
    @expand="(p, s) => router.push({ name: 'search', params: { provider: p }, query: { q: s } })"
  />
  <template v-else>
    <SearchBar v-model="input" @submit="(s) => router.replace({ query: { q: s } })">
      <button class="btn btn-outline-secondary" type="button" :disabled="!input.trim()" title="open the manga with this id" data-test="open-id" @click="open(input.trim())">By id</button>
    </SearchBar>
    <ProviderDisabled v-if="providers.isDisabled(provider)" :provider="provider" @enabled="load()" />
    <LoadState v-else :loading="loading" :error="error" :empty="!loading && q !== '' && data && !data.length" empty-text="Nothing found." />
    <div v-if="data?.length" class="row">
      <div v-for="m in pager.items.value" :key="m.id" class="col-6 col-md-4 col-lg-3 col-xl-2 mb-3">
        <div class="card h-100 clickable" data-test="search-result" @click="open(m.id)">
          <img v-if="m.cover && !broken.has(m.id)" :src="imageURL(m.cover, m.url)" class="card-img-top cover-card" loading="lazy" alt="" @error="broken.add(m.id)" />
          <div v-else class="card-img-top cover-card d-flex align-items-center justify-content-center text-secondary"><i class="bi bi-image fs-2" /></div>
          <div class="card-body p-2">
            <div class="small fw-semibold clamp-2" :title="`${m.title} (${m.id})`">{{ m.title }}</div>
          </div>
        </div>
      </div>
    </div>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>
</template>
