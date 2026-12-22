<script setup lang="ts">
import MangaCard from '@/components/MangaCard.vue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import SearchBar from '@/components/SearchBar.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { crumbs } from '@/stores/crumbs'
import { useProviders } from '@/stores/providers'
import ProviderDisabled from '@/components/ProviderDisabled.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const providers = useProviders()
// one provider's whole answer, and a manga by its id
const provider = computed(() => String(route.params.provider))
const q = computed(() => String(route.query.q ?? ''))
const input = ref(q.value)

const quoted = () => (q.value ? t('search.quoted', { q: q.value }) : t('search.search'))
crumbs(() => [
  { title: t('provider_manga.crumb'), to: { name: 'providers' } },
  {
    title: t('search.crumb_provider', { provider: providers.name(provider.value), q: quoted() })
  }
])

const { data, loading, error, load } = useLoad(
  () =>
    q.value
      ? ok(
          client.GET('/v1/providers/{provider}/search', {
            params: { path: { provider: provider.value }, query: { q: q.value } }
          })
        )
      : Promise.resolve([]),
  [provider, q]
)
const pager = usePager(data, 60)
function open(id: string) {
  router.push({ name: 'provider-manga', params: { provider: provider.value, manga: id } })
}
</script>

<template>
  <SearchBar v-model="input" @submit="(s) => router.replace({ query: { q: s } })">
    <button
      class="btn btn-outline-secondary"
      type="button"
      :disabled="!input.trim()"
      :title="t('search.by_id_tip')"
      data-test="open-id"
      @click="open(input.trim())"
    >
      {{ t('search.by_id') }}
    </button>
  </SearchBar>
  <ProviderDisabled v-if="providers.isDisabled(provider)" :provider="provider" @enabled="load()" />
  <LoadState
    v-else
    :loading="loading"
    :error="error"
    :empty="!loading && q !== '' && data && !data.length"
    :empty-text="t('search.nothing_found')"
  />
  <div v-if="data?.length" class="row">
    <div v-for="m in pager.items.value" :key="m.id" class="col-6 col-md-4 col-lg-3 col-xl-2 mb-3">
      <MangaCard class="h-100" :manga="m" goes data-test="search-result" @click="open(m.id)" />
    </div>
  </div>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>
