<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { LibraryCover, Manga, MetadataResult } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import LoadingBadge from '@/components/LoadingBadge.vue'
import MangaCard from '@/components/MangaCard.vue'
import ModalShell from '@/components/ModalShell.vue'
import MultiSearch from '@/components/MultiSearch.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames } from '@/composables/format'
import { useMetadataSearch } from '@/composables/metadataSearch'
import { loadMetadataSources } from '@/composables/metadataSources'
import { useAction } from '@/composables/useAction'
import { useProviders } from '@/stores/providers'

// a cover for the library manga from any metadata site or provider: the sites are searched by
// the manga's title right away, the providers with enter. A card is picked, the footer shows it
// with its size; Keep adds it to the manga's covers and stays, Use closes with it (the caller
// plans making it the cover). The manga isn't linked to what's picked.
const props = defineProps<{ manga: number; title: string }>()
const emit = defineEmits<{ close: []; kept: [cover: LibraryCover]; use: [cover: LibraryCover] }>()
const { t } = useI18n()
const action = useAction()
const providers = useProviders()
const { searches, search } = useMetadataSearch()
const error = ref('')

async function searchSites(q: string) {
  try {
    search(
      (await loadMetadataSources()).filter((s) => s.enabled),
      q
    )
  } catch (e) {
    error.value = errorMessage(e)
  }
}
onMounted(() => searchSites(props.title))

interface Pick {
  source: string
  id: string
  title: string
  src: string
  provider?: boolean
}
const picked = ref<Pick>()
const size = ref('')
const failed = ref(false)
const kept = ref(new Set<string>())
const key = (p: { source: string; id: string }) => `${p.source}/${p.id}`
const pickedKey = computed(() => (picked.value ? key(picked.value) : ''))
const sourceName = computed(() => {
  const p = picked.value
  if (!p) return ''
  return p.provider ? providers.name(p.source) : (sourceNames[p.source] ?? p.source)
})

function pick(p: Pick) {
  if (key(p) === pickedKey.value) return
  picked.value = p
  size.value = ''
  failed.value = false
}
const pickSite = (source: string, r: MetadataResult) =>
  pick({ source, id: r.id, title: r.title, src: r.cover ? imageURL(r.cover) : '' })
const pickProvider = (source: string, m: Manga) =>
  pick({
    source,
    id: m.id,
    title: m.title,
    src: m.cover ? imageURL(m.cover, m.url) : '',
    provider: true
  })
function loaded(e: Event) {
  const i = e.target as HTMLImageElement
  size.value = `${i.naturalWidth}×${i.naturalHeight}`
}

async function keep(use: boolean) {
  const p = picked.value
  if (!p) return
  const cover = await action.run(
    () =>
      ok(
        client.POST('/v1/library/mangas/{id}/covers/from', {
          params: { path: { id: props.manga } },
          body: { source: p.source, id: p.id, query: p.title }
        })
      ),
    t('covers.find.kept')
  )
  if (!cover) return
  kept.value.add(key(p))
  if (use) emit('use', cover)
  else emit('kept', cover)
}
</script>

<template>
  <ModalShell
    open
    :title="t('covers.find.title', { title })"
    size="large"
    tall
    :busy="action.busy.value"
    data-test="cover-search"
    @close="emit('close')"
  >
    <MultiSearch
      small
      search-always
      :query="title"
      :picked="picked?.provider ? pickedKey : undefined"
      :placeholder="t('covers.find.placeholder')"
      @search="(q, one) => one || searchSites(q)"
      @pick="pickProvider"
    >
      <template #between>
        <p v-if="error" class="small text-danger">{{ error }}</p>
        <div v-if="searches.length" class="card provider-list mb-3">
          <div
            v-for="s in searches"
            :key="s.source.code"
            class="provider-row"
            :data-test="`cover-site-${s.source.code}`"
          >
            <div class="provider-line">
              <span class="provider-name text-truncate"
                ><SiteIcon :source="s.source.code" class="me-1" /><span class="fw-semibold">{{
                  s.source.name
                }}</span></span
              >
              <span class="provider-about" />
              <LoadingBadge v-if="s.loading" :text="t('search.searching')" />
              <span v-else-if="s.results?.length" class="badge text-bg-secondary">{{
                s.results.length
              }}</span>
              <span v-else-if="!s.error" class="small text-secondary text-nowrap">{{
                t('search.nothing_found')
              }}</span>
            </div>
            <div v-if="s.error" class="small text-danger mt-1">{{ s.error }}</div>
            <div v-if="s.results?.length" class="strip py-2">
              <MangaCard
                v-for="r in s.results"
                :key="r.id"
                :manga="{ id: r.id, title: r.title, cover: r.cover }"
                :picked="pickedKey === `${s.source.code}/${r.id}`"
                data-test="cover-result"
                @click="pickSite(s.source.code, r)"
              />
            </div>
          </div>
        </div>
      </template>
    </MultiSearch>
    <template #footer>
      <div class="d-flex align-items-center gap-2 w-100">
        <template v-if="picked">
          <img
            v-if="picked.src && !failed"
            :key="picked.src"
            :src="picked.src"
            class="cover-pick"
            alt=""
            @load="loaded"
            @error="failed = true"
          />
          <div class="min-w-0 me-auto small">
            <div class="fw-semibold text-truncate">{{ picked.title }}</div>
            <div class="text-secondary" data-test="picked-cover">
              {{ sourceName }}<template v-if="size"> · {{ size }}</template>
              <template v-if="!picked.src || failed"> · {{ t('covers.find.no_image') }}</template>
            </div>
          </div>
          <button
            type="button"
            class="btn btn-outline-primary text-nowrap"
            :title="t('covers.find.keep_tip')"
            :disabled="action.busy.value || !picked.src || kept.has(pickedKey)"
            data-test="keep-cover"
            @click="keep(false)"
          >
            {{ kept.has(pickedKey) ? t('covers.find.is_kept') : t('covers.find.keep') }}
          </button>
          <button
            type="button"
            class="btn btn-primary text-nowrap"
            :disabled="action.busy.value || !picked.src"
            data-test="use-found-cover"
            @click="keep(true)"
          >
            {{ t('covers.use') }}
          </button>
        </template>
        <span v-else class="small text-secondary">{{ t('covers.find.pick_one') }}</span>
      </div>
    </template>
  </ModalShell>
</template>

<style scoped>
.strip {
  display: flex;
  gap: 0.5rem;
  overflow-x: auto;
}
.strip > * {
  flex: 0 0 9.5rem;
}
</style>
