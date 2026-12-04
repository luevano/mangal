<script setup lang="ts">
import { computed, nextTick, onScopeDispose, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import { imageURL } from '@/api/urls'
import type { MetadataResult, MetadataSource } from '@/api/schemas'
import { num, sourceSearchURL } from '@/composables/format'
import { richText } from '@/composables/richText'
import SiteIcon from '@/components/SiteIcon.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import { useStatus } from '@/stores/status'

// MetadataPicker is the TUI's metadata search (bindings s, links): search every source at
// once (or the given ones), one request each, so each fills in as it answers: the closest
// match first, pick one (the caller plans the binding or the link).
const props = defineProps<{ open: boolean; title: string; query?: string; source?: string; sources?: string[] }>()
const emit = defineEmits<{ close: []; pick: [result: MetadataResult, source: MetadataSource] }>()

interface SourceResults {
  source: MetadataSource
  loading: boolean
  error: string
  results?: MetadataResult[]
}

const st = useStatus()
// an off site needs the server's API client (Accounts) or its setting turned on (Config)
const needsClient = (s: MetadataSource) => /API client/.test(s.reason ?? '')

const all = ref<MetadataSource[]>([])
const q = ref(props.query ?? '')
const searches = ref<SourceResults[]>([])
const error = ref('')
const loadingDetails = ref<MetadataResult>()
let abort: AbortController | undefined

// the one asked for first
const sources = computed(() =>
  all.value.filter((s) => !props.sources || props.sources.includes(s.code)).sort((a, b) => Number(b.code === props.source) - Number(a.code === props.source))
)
const enabled = computed(() => sources.value.filter((s) => s.enabled))
const searching = computed(() => searches.value.some((s) => s.loading))

function search() {
  abort?.abort()
  const query = q.value.trim()
  if (!query) return
  const ctl = (abort = new AbortController())
  searches.value = enabled.value.map((source) => ({ source, loading: true, error: '' }))
  searches.value.forEach(async (s) => {
    try {
      s.results = await ok(client.GET('/v1/metadata/{source}/search', { params: { path: { source: s.source.code }, query: { q: query } }, signal: ctl.signal }))
    } catch (e) {
      if (ctl.signal.aborted) return
      s.error = errorMessage(e)
    }
    s.loading = false
  })
}

// a result the search only answered part of, whole in its place (a binding's or a link's plan
// fetches its own)
async function details(s: SourceResults, r: MetadataResult) {
  loadingDetails.value = r
  try {
    const [whole] = await ok(client.GET('/v1/metadata/{source}/search', { params: { path: { source: s.source.code }, query: { q: `id:${r.id}` } }, signal: abort?.signal }))
    if (whole && s.results) s.results[s.results.indexOf(r)] = { ...whole, score: r.score, bad: r.bad }
    else s.error = `${s.source.name} ${r.id} isn't there any more`
  } catch (e) {
    if (!abort?.signal.aborted) s.error = errorMessage(e)
  }
  loadingDetails.value = undefined
}

// a result's description: 2 lines, "more" opens the whole row (only when it's cut)
const openRows = reactive(new Set<string>())
const cutRows = reactive(new Set<string>())
const rowKey = (s: SourceResults, r: MetadataResult) => `${s.source.code}:${r.id}`
function measure(key: string, el: unknown) {
  if (!(el instanceof HTMLElement)) return
  nextTick(() => {
    if (el.scrollHeight > el.clientHeight + 1) cutRows.add(key)
  })
}
function toggleRow(key: string) {
  if (openRows.has(key)) openRows.delete(key)
  else openRows.add(key)
}

watch(
  () => props.open,
  async (open) => {
    if (!open) {
      abort?.abort()
      return
    }
    q.value = props.query ?? ''
    searches.value = []
    error.value = ''
    if (!all.value.length) {
      try {
        all.value = await ok(client.GET('/v1/metadata/sources'))
      } catch (e) {
        error.value = errorMessage(e)
        return
      }
    }
    search()
  },
  { immediate: true }
)
onScopeDispose(() => abort?.abort())
</script>

<template>
  <template v-if="open">
    <div class="modal d-block" tabindex="-1" role="dialog" aria-modal="true" data-test="metadata-picker">
      <div class="modal-dialog modal-dialog-scrollable modal-lg picker-dialog">
        <div class="modal-content">
          <div class="modal-header">
            <h5 class="modal-title">{{ title }}</h5>
            <button type="button" class="btn-close" aria-label="Close" @click="emit('close')" />
          </div>
          <div class="modal-body"><div class="picker-body">
            <form class="d-flex flex-wrap gap-2 mb-2" @submit.prevent="search">
              <input v-model="q" class="form-control form-control-sm flex-grow-1 w-auto" placeholder="title, or an id" data-test="metadata-query" />
              <button class="btn btn-sm btn-primary" type="submit" :disabled="searching || !enabled.length"><i class="bi bi-search" /></button>
            </form>
            <p v-for="s in sources.filter((s) => !s.enabled)" :key="s.code" class="small text-secondary mb-1" :title="s.reason" data-test="metadata-off">
              <i class="bi bi-slash-circle me-1" /><SiteIcon :source="s.code" /> {{ s.name }} isn't searched:
              <template v-if="needsClient(s)">
                it needs the server's API client.
                <RouterLink v-if="st.allows('PUT /v1/accounts/clients/{source}')" class="btn btn-setting ms-1" :to="{ name: 'accounts' }" @click="emit('close')"><i class="bi bi-gear me-1" />Set it up</RouterLink>
                <template v-else>Ask an admin to set it up.</template>
              </template>
              <template v-else>
                it's turned off.
                <RouterLink v-if="st.allows('PUT /v1/config/{key}')" class="btn btn-setting ms-1" :to="{ name: 'config', query: { q: `metadata.${s.key}.enabled` } }" @click="emit('close')"><i class="bi bi-gear me-1" />Turn it on</RouterLink>
                <template v-else>Ask an admin to turn it on.</template>
              </template>
            </p>
            <p v-if="error" class="small text-danger">{{ error }}</p>
            <section v-for="s in searches" :key="s.source.code" class="card mb-3" :data-test="`metadata-source-${s.source.code}`">
              <div class="card-header d-flex align-items-center gap-2 py-1">
                <SiteIcon :source="s.source.code" />
                <a v-if="sourceSearchURL(s.source.code, q)" class="fw-semibold link-body-emphasis" :href="sourceSearchURL(s.source.code, q)" target="_blank" rel="noopener noreferrer" :title="`This search on ${s.source.name}`">{{ s.source.name }}</a>
                <span v-else class="fw-semibold">{{ s.source.name }}</span>
                <span v-if="s.loading" class="spinner-border spinner-border-sm" role="status" aria-label="Searching" />
                <span v-else-if="s.results" class="badge text-bg-secondary">{{ s.results.length }}</span>
                <small v-if="s.source.code === 'mu'" class="ms-auto text-secondary" data-test="metadata-credit">
                  Data from <a href="https://www.mangaupdates.com/" target="_blank" rel="noopener noreferrer">MangaUpdates</a>
                </small>
              </div>
              <p v-if="s.error" class="small text-danger m-2" data-test="metadata-error">{{ s.error }}</p>
              <p v-else-if="s.results && !s.results.length" class="text-secondary small m-2">Nothing found.</p>
              <div v-if="s.results?.length" class="list-group list-group-flush picker-results">
                <div v-for="(r, i) in s.results" :key="r.id" class="list-group-item d-flex gap-3 align-items-start" :class="{ 'top-pick': i === 0 && !r.bad }" data-test="metadata-result">
                  <img v-if="r.cover" :src="imageURL(r.cover)" alt="" class="picker-cover" loading="lazy" />
                  <div v-else class="picker-cover bg-body-secondary" />
                  <div class="me-auto min-w-0">
                    <div class="fw-semibold">{{ r.title }}<span v-if="r.year" class="text-secondary fw-normal"> ({{ r.year }})</span></div>
                    <div class="small text-secondary dot-list">
                      <span v-if="r.format">{{ r.format.toLowerCase() }}</span>
                      <span v-if="r.status"><PublicationBadge :status="r.status" /></span>
                      <span v-if="r.chapters">{{ num(r.chapters) }} chapters</span>
                      <span v-if="r.authors?.length">{{ r.authors.slice(0, 2).join(', ') }}</span>
                    </div>
                    <div class="small">
                      <a :href="r.url" target="_blank" rel="noopener noreferrer">{{ s.source.name }} {{ r.id }}</a>
                      <span v-if="r.bad" class="badge text-bg-warning ms-2" title="too unlike the search to be used automatically">bad match {{ Math.round(r.score * 100) }}%</span>
                    </div>
                    <template v-if="r.description">
                      <!-- eslint-disable-next-line vue/no-v-html -- sanitized by richText -->
                      <div :ref="(el) => measure(rowKey(s, r), el)" class="small mt-1 picker-description" :class="{ 'clamp-2': !openRows.has(rowKey(s, r)) }" v-html="richText(r.description)" />
                      <button v-if="cutRows.has(rowKey(s, r))" type="button" class="btn btn-link btn-sm p-0" @click="toggleRow(rowKey(s, r))">{{ openRows.has(rowKey(s, r)) ? 'less' : 'more' }}</button>
                    </template>
                  </div>
                  <button v-if="r.partial" class="btn btn-sm btn-outline-secondary" :disabled="!!loadingDetails" data-test="metadata-details" @click="details(s, r)">
                    <span v-if="loadingDetails === r" class="spinner-border spinner-border-sm" role="status" aria-label="Loading" />
                    <template v-else>Details</template>
                  </button>
                  <button class="btn btn-sm btn-outline-primary" data-test="metadata-pick" @click="emit('pick', r, s.source)">Pick</button>
                </div>
              </div>
            </section>
          </div></div>
          <div v-if="$slots.options" class="modal-footer justify-content-start small" data-test="metadata-options"><slot name="options" /></div>
        </div>
      </div>
    </div>
    <div class="modal-backdrop show" />
  </template>
</template>

<style scoped>
/* a little wider than its boxes, on the right: room for the popup's own scroll */
.picker-dialog {
  --bs-modal-width: calc(800px + 3ch);
}
.picker-body {
  max-width: 48rem;
}
/* the closest match */
.top-pick {
  background-color: var(--crumb-bg);
  box-shadow: inset 3px 0 0 var(--crumb-border);
}
.picker-cover {
  width: 3.5rem;
  aspect-ratio: 5 / 7;
  object-fit: cover;
  flex-shrink: 0;
}
/* two results in view, the rest scroll */
.picker-results {
  max-height: 13rem;
  overflow-y: auto;
}
.picker-description :deep(p) {
  margin-bottom: 0.25em;
}
</style>
