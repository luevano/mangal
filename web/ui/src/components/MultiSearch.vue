<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { imageURL } from '@/api/urls'
import type { Manga } from '@/api/schemas'
import ProviderFilter from '@/components/ProviderFilter.vue'
import SearchBar from '@/components/SearchBar.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useMultiSearch } from '@/composables/multiSearch'
import { useProviders } from '@/stores/providers'
import { useSearchPicks } from '@/stores/searchPicks'

// searches the picked providers at once (useSearchPicks under storageKey), each in its own
// box filling in as it answers: two rows of mangas that scroll sideways, a card click picks
// the manga, "show all" (expand) opens the provider's whole answer. only: that provider
// alone, without the filter
const props = defineProps<{ storageKey: string; query?: string; exclude?: string; only?: string; picked?: string; expand?: boolean }>()
const emit = defineEmits<{ search: [q: string]; pick: [provider: string, manga: Manga]; expand: [provider: string, q: string] }>()

const providers = useProviders()
const picks = useSearchPicks()
const loadError = ref('')
const input = ref(props.query ?? '')
const searched = ref('')
const { results, search } = useMultiSearch()
// covers that failed to load show the placeholder
const broken = reactive(new Set<string>())
const listed = computed(() => providers.enabled.filter((p) => p.id !== props.exclude && (!props.only || p.id === props.only)))
const asked = computed(() => listed.value.filter((p) => props.only || picks.isOn(props.storageKey, p.id)))

onMounted(async () => {
  await providers.load()
  if (providers.error) loadError.value = providers.error
  else if (props.only && !listed.value.length) loadError.value = `${props.only} isn't installed`
  else if (input.value.trim()) submit(input.value.trim())
})

// in the providers' order, those that found nothing after, those that failed last
const rank = (r: (typeof results.value)[number]) => (r.error ? 2 : !r.loading && !r.mangas.length ? 1 : 0)
const ordered = computed(() => [...results.value].sort((a, b) => rank(a) - rank(b)))

// one row while it fits (8 cards), then two rows, the rest further right
const stripColumns = (n: number) => Math.max(Math.ceil(n / 2), Math.min(n, 8))

function submit(q: string) {
  searched.value = q
  search(asked.value, q)
  emit('search', q)
}
</script>

<template>
  <SearchBar v-model="input" narrow :disabled="!asked.length" @submit="submit">
    <ProviderFilter v-if="!only" :storage-key="storageKey" :ids="listed.map((p) => p.id)" />
  </SearchBar>
  <div v-if="loadError" class="alert alert-danger">{{ loadError }}</div>
  <section v-for="r in ordered" :key="r.provider.id" class="card mb-3" data-test="multi-section">
    <div class="card-header d-flex align-items-center gap-2 py-1">
      <SiteIcon :provider="r.provider.id" />
      <span class="fw-semibold">{{ r.provider.name }}</span>
      <span v-if="r.loading" class="spinner-border spinner-border-sm" role="status" aria-label="Searching" />
      <span v-else-if="!r.error" class="badge text-bg-secondary">{{ r.mangas.length }}</span>
      <button v-if="expand && !r.loading && r.mangas.length" type="button" class="opens btn btn-sm btn-link ms-auto py-0" data-test="multi-expand" @click="emit('expand', r.provider.id, searched)">
        Show all
      </button>
    </div>
    <div v-if="r.error" class="small text-danger m-2" data-test="multi-error">{{ r.error }}</div>
    <div v-else-if="!r.loading && !r.mangas.length" class="small text-secondary m-2">Nothing found.</div>
    <div v-else class="result-strip p-2" :style="{ gridTemplateColumns: `repeat(${stripColumns(r.loading ? 4 : r.mangas.length)}, 9.5rem)` }">
      <template v-if="r.loading">
        <div v-for="n in 4" :key="n" class="card placeholder-glow" data-test="multi-placeholder">
          <div class="card-img-top cover-card placeholder" />
          <div class="card-body p-2"><span class="placeholder col-10" /><span class="placeholder col-6" /></div>
        </div>
      </template>
      <div v-for="m in r.mangas" :key="m.id" class="card clickable" :class="{ 'border-primary': picked === `${r.provider.id}/${m.id}` }" data-test="multi-result" @click="emit('pick', r.provider.id, m)">
        <img v-if="m.cover && !broken.has(r.provider.id + m.id)" :src="imageURL(m.cover, m.url)" class="card-img-top cover-card" loading="lazy" alt="" @error="broken.add(r.provider.id + m.id)" />
        <div v-else class="card-img-top cover-card d-flex align-items-center justify-content-center text-secondary"><i class="bi bi-image fs-2" /></div>
        <div class="card-body p-2">
          <div class="small fw-semibold clamp-2" :title="`${m.title} (${m.id})`">{{ m.title }}</div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
/* at most two rows (stripColumns), scrolls sideways */
.result-strip {
  display: grid;
  gap: 0.5rem;
  overflow-x: auto;
}
</style>
