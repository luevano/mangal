<script setup lang="ts">
import { computed, nextTick, onScopeDispose, reactive, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { MetadataResult, MetadataSource } from '@/api/schemas'
import { sourceSearchURL } from '@/composables/format'
import { richText } from '@/composables/richText'
import SiteIcon from '@/components/SiteIcon.vue'
import MetadataCard from '@/components/MetadataCard.vue'
import ModalShell from '@/components/ModalShell.vue'
import { useStatus } from '@/stores/status'
import SettingLink from '@/components/SettingLink.vue'
import { loadMetadataSources } from '@/composables/metadataSources'

// MetadataPicker is the TUI's metadata search (bindings s, links): search every source at
// once (or the given ones), one request each, so each fills in as it answers: the closest
// match first, pick one (the caller plans the binding or the link).
// bound: the ids the manga has now (shown on top of their site, marked in the results, a pick
// replaces them: the pick hands on the one bound now, for the before and after)
const props = defineProps<{ open: boolean; title: string; query?: string; source?: string; sources?: string[]; bound?: { source: string; id: string }[] }>()
const emit = defineEmits<{ close: []; pick: [result: MetadataResult, source: MetadataSource, before?: MetadataResult] }>()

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

const boundOf = (s: SourceResults) => props.bound?.find((b) => b.source === s.source.code)
const isBound = (s: SourceResults, r: MetadataResult) => boundOf(s)?.id === r.id
// what's bound now, whole (null: the site hasn't it)
const now = ref<Record<string, MetadataResult | null | undefined>>({})
function loadBound() {
  now.value = {}
  for (const s of enabled.value) {
    const b = props.bound?.find((x) => x.source === s.code)
    if (!b) continue
    ok(client.GET('/v1/metadata/{source}/search', { params: { path: { source: s.code }, query: { q: `id:${b.id}` } }, signal: abort?.signal }))
      .then(([whole]) => (now.value[s.code] = whole ?? null))
      .catch(() => (now.value[s.code] = null))
  }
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
        all.value = await loadMetadataSources()
      } catch (e) {
        error.value = errorMessage(e)
        return
      }
    }
    search()
    loadBound()
  },
  { immediate: true }
)
onScopeDispose(() => abort?.abort())
</script>

<template>
  <ModalShell :title="title" :open="open" size="lg" dialog-class="picker-dialog" data-test="metadata-picker" @close="emit('close')">
    <div class="picker-body">
            <form class="d-flex flex-wrap gap-2 mb-2" @submit.prevent="search">
              <input v-model="q" class="form-control form-control-sm flex-grow-1 w-auto" placeholder="title, or an id" data-test="metadata-query" />
              <button class="btn btn-sm btn-primary" type="submit" :disabled="searching || !enabled.length"><i class="bi bi-search" /></button>
            </form>
            <p v-for="s in sources.filter((s) => !s.enabled)" :key="s.code" class="small text-secondary mb-1" :title="s.reason" data-test="metadata-off">
              <i class="bi bi-slash-circle me-1" /><SiteIcon :source="s.code" /> {{ s.name }} isn't searched:
              <template v-if="needsClient(s)">
                it needs the server's API client.
                <SettingLink v-if="st.allows('PUT /v1/accounts/clients/{source}')" class="ms-1" :to="{ name: 'accounts' }" @click="emit('close')">Set it up</SettingLink>
                <template v-else>Ask an admin to set it up.</template>
              </template>
              <template v-else>
                it's turned off.
                <SettingLink v-if="st.allows('PUT /v1/config/{key}')" class="ms-1" :setting="`metadata.${s.key}.enabled`" @click="emit('close')">Turn it on</SettingLink>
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
              <div v-if="boundOf(s)" class="p-2 border-bottom bound-now" data-test="metadata-bound-now">
                <div class="small text-secondary mb-1">Bound now: a pick replaces it</div>
                <MetadataCard v-if="now[s.source.code]" :r="now[s.source.code]!" :source="s.source.code" />
                <span v-else-if="now[s.source.code] === null" class="small">{{ s.source.name }} {{ boundOf(s)!.id }} (not found on the site)</span>
                <span v-else class="spinner-border spinner-border-sm" role="status" aria-label="Loading" />
              </div>
              <p v-if="s.error" class="small text-danger m-2" data-test="metadata-error">{{ s.error }}</p>
              <p v-else-if="s.results && !s.results.length" class="text-secondary small m-2">Nothing found.</p>
              <div v-if="s.results?.length" class="list-group list-group-flush picker-results">
                <div v-for="(r, i) in s.results" :key="r.id" class="list-group-item" :class="{ 'top-pick': i === 0 && !r.bad && !isBound(s, r), 'bound-pick': isBound(s, r) }" data-test="metadata-result">
                  <MetadataCard :r="r" :source="s.source.code">
                    <template #badges>
                      <span v-if="isBound(s, r)" class="badge text-bg-info ms-2" data-test="metadata-bound">bound now</span>
                      <span v-if="r.bad" class="badge text-bg-warning ms-2" title="too unlike the search to be used automatically">bad match {{ Math.round(r.score * 100) }}%</span>
                    </template>
                    <template v-if="r.description" #body>
                      <!-- eslint-disable-next-line vue/no-v-html -- sanitized by richText -->
                      <div :ref="(el) => measure(rowKey(s, r), el)" class="small mt-1 picker-description" :class="{ 'clamp-2': !openRows.has(rowKey(s, r)) }" v-html="richText(r.description)" />
                      <button v-if="cutRows.has(rowKey(s, r))" type="button" class="btn btn-link btn-sm p-0" @click="toggleRow(rowKey(s, r))">{{ openRows.has(rowKey(s, r)) ? 'less' : 'more' }}</button>
                    </template>
                    <div class="d-flex flex-column gap-1">
                      <button v-if="isBound(s, r)" class="btn btn-sm btn-outline-secondary" disabled>Bound</button>
                      <button
                        v-else
                        class="btn btn-sm btn-outline-primary"
                        :title="boundOf(s) ? `Replaces ${s.source.name} ${boundOf(s)!.id}, bound now` : `Bind ${s.source.name} ${r.id}`"
                        data-test="metadata-pick"
                        @click="emit('pick', r, s.source, now[s.source.code] ?? undefined)"
                      >
                        {{ boundOf(s) ? 'Replace' : 'Pick' }}
                      </button>
                      <a v-if="r.url" class="btn btn-sm btn-outline-secondary text-nowrap" :href="r.url" target="_blank" rel="noopener noreferrer" :title="`Open on ${s.source.name}`" data-test="metadata-open"><i class="bi bi-box-arrow-up-right" /> Open</a>
                      <button v-if="r.partial" class="btn btn-sm btn-outline-secondary" :disabled="!!loadingDetails" data-test="metadata-details" @click="details(s, r)">
                        <span v-if="loadingDetails === r" class="spinner-border spinner-border-sm" role="status" aria-label="Loading" />
                        <template v-else>Details</template>
                      </button>
                    </div>
                  </MetadataCard>
                </div>
              </div>
            </section>
    </div>
    <template v-if="$slots.options" #footer>
      <div class="d-flex flex-wrap justify-content-start small w-100" data-test="metadata-options"><slot name="options" /></div>
    </template>
  </ModalShell>
</template>

<style scoped>
/* a little wider than its boxes, on the right: room for the popup's own scroll */
:global(.picker-dialog) {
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
/* the id bound now: marked like the crumbs' current step */
.bound-pick,
.bound-now {
  background-color: color-mix(in srgb, var(--bs-info) 8%, transparent);
  box-shadow: inset 3px 0 0 var(--bs-info);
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
