<script setup lang="ts">
import ExternalLink from '@/components/ExternalLink.vue'
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { MetadataResult, MetadataSource } from '@/api/schemas'
import { sourceSearchURL } from '@/composables/format'
import SiteIcon from '@/components/SiteIcon.vue'
import HelpText from '@/components/HelpText.vue'
import SearchBar from '@/components/SearchBar.vue'
import ExpandLine from '@/components/ExpandLine.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import MetadataCard from '@/components/MetadataCard.vue'
import MatchPill from '@/components/MatchPill.vue'
import ModalShell from '@/components/ModalShell.vue'
import { useStatus } from '@/stores/status'
import SettingLink from '@/components/SettingLink.vue'
import { loadMetadataSources } from '@/composables/metadataSources'

// MetadataPicker is the TUI's metadata search (bindings s, links): search every source at
// once (or the given ones), one request each, so each fills in as it answers: the closest
// match first, pick one (the caller plans the binding or the link).
// bound: the ids the manga has now (shown on top of their site, marked in the results, a pick
// replaces them: the pick hands on the one bound now, for the before and after)
// folder: the ids the folder name's tags give ([alid-N]), offered when not bound
const props = defineProps<{
  open: boolean
  title: string
  query?: string
  source?: string
  sources?: string[]
  bound?: { source: string; id: string }[]
  folder?: { source: string; id: string }[]
}>()
const emit = defineEmits<{
  close: []
  pick: [result: MetadataResult, source: MetadataSource, before?: MetadataResult]
}>()
const { t } = useI18n()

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

// a site without its API client can't be searched, but an id of it can still be bound (the server
// takes it unchecked): typed, or its page's link
const ids = ref<Record<string, string>>({})
function idOf(s: MetadataSource) {
  const text = (ids.value[s.code] ?? '').trim()
  const id = text.startsWith(s.url) ? text.slice(s.url.length).split(/[/?#]/)[0]! : text
  return /^[1-9]\d*$/.test(id) ? id : ''
}
function pickID(s: MetadataSource) {
  const id = idOf(s)
  if (id) emit('pick', { source: s.code, id, title: '', url: s.url + id, score: 1, bad: false }, s)
}

// the one asked for first
const sources = computed(() =>
  all.value
    .filter((s) => !props.sources || props.sources.includes(s.code))
    .sort((a, b) => Number(b.code === props.source) - Number(a.code === props.source))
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
      s.results = await ok(
        client.GET('/v1/metadata/{source}/search', {
          params: { path: { source: s.source.code }, query: { q: query } },
          signal: ctl.signal
        })
      )
    } catch (e) {
      if (ctl.signal.aborted) return
      s.error = errorMessage(e)
    }
    s.loading = false
  })
}

const boundOf = (s: SourceResults) => props.bound?.find((b) => b.source === s.source.code)
const isBound = (s: SourceResults, r: MetadataResult) => boundOf(s)?.id === r.id
// on top: what's bound now and what the folder name's tags say (when not bound), whole
// (null: the site hasn't it)
const tops = computed(() => {
  const out: { kind: 'bound' | 'folder'; source: MetadataSource; id: string; key: string }[] = []
  for (const source of enabled.value) {
    const b = props.bound?.find((x) => x.source === source.code)
    if (b) out.push({ kind: 'bound', source, id: b.id, key: 'bound' + source.code })
    const f = props.folder?.find((x) => x.source === source.code)
    if (f && f.id !== b?.id)
      out.push({ kind: 'folder', source, id: f.id, key: 'folder' + source.code })
  }
  return out
})
// the line has every id, a site that isn't searched too (nothing to see under it)
const topGroups = computed(() =>
  (['bound', 'folder'] as const)
    .map((kind) => {
      const list = tops.value.filter((x) => x.kind === kind)
      const ids =
        kind === 'bound'
          ? (props.bound ?? []).filter((b) => !props.sources || props.sources.includes(b.source))
          : list.map((x) => ({ source: x.source.code, id: x.id }))
      return { kind, tops: list, ids }
    })
    .filter((g) => g.ids.length)
)
const now = ref<Record<string, MetadataResult | null | undefined>>({})
function loadBound() {
  now.value = {}
  for (const t of tops.value) {
    ok(
      client.GET('/v1/metadata/{source}/search', {
        params: { path: { source: t.source.code }, query: { q: `id:${t.id}` } },
        signal: abort?.signal
      })
    )
      .then(([whole]) => (now.value[t.key] = whole ?? null))
      .catch(() => (now.value[t.key] = null))
  }
}

// a result the search only answered part of, whole in its place (a binding's or a link's plan
// fetches its own)
async function details(s: SourceResults, r: MetadataResult) {
  loadingDetails.value = r
  try {
    const [whole] = await ok(
      client.GET('/v1/metadata/{source}/search', {
        params: { path: { source: s.source.code }, query: { q: `id:${r.id}` } },
        signal: abort?.signal
      })
    )
    if (whole && s.results)
      s.results[s.results.indexOf(r)] = { ...whole, score: r.score, bad: r.bad }
    else s.error = t('metadata.picker.not_there', { site: s.source.name, id: r.id })
  } catch (e) {
    if (!abort?.signal.aborted) s.error = errorMessage(e)
  }
  loadingDetails.value = undefined
}

watch(
  () => props.open,
  async (open) => {
    if (!open) {
      abort?.abort()
      return
    }
    q.value = props.query ?? ''
    ids.value = {}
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
  <ModalShell
    :title="title"
    :open="open"
    size="medium"
    :tall="!sources.length || enabled.length > 0"
    data-test="metadata-picker"
    @close="emit('close')"
  >
    <div>
      <SearchBar
        v-if="!sources.length || enabled.length"
        v-model="q"
        small
        history="metadata"
        class="mb-2"
        :placeholder="t('metadata.picker.placeholder')"
        :disabled="searching || !enabled.length"
        data-test="metadata-query"
        @submit="search"
      />
      <template v-for="s in sources.filter((s) => !s.enabled)" :key="s.code">
        <p class="small text-secondary mb-1" :title="s.reason" data-test="metadata-off">
          <i class="bi bi-slash-circle me-1" /><SiteIcon :source="s.code" />
          {{ t('metadata.picker.not_searched', { site: s.name }) }}
          <template v-if="needsClient(s)">
            {{ t('metadata.picker.needs_client') }}
            <SettingLink
              v-if="st.allows('PUT /v1/accounts/clients/{source}')"
              class="ms-1"
              :to="{ name: 'accounts' }"
              @click="emit('close')"
              >{{ t('metadata.picker.set_up') }}</SettingLink
            >
            <template v-else>{{ t('metadata.picker.ask_set_up') }}</template>
          </template>
          <template v-else>
            {{ t('metadata.picker.turned_off') }}
            <SettingLink
              v-if="st.allows('PUT /v1/config/{key}')"
              class="ms-1"
              :setting="`metadata.${s.key}.enabled`"
              @click="emit('close')"
              >{{ t('metadata.picker.turn_on') }}</SettingLink
            >
            <template v-else>{{ t('metadata.picker.ask_turn_on') }}</template>
          </template>
        </p>
        <form v-if="needsClient(s)" class="mb-3" @submit.prevent="pickID(s)">
          <div class="input-group input-group-sm">
            <input
              v-model="ids[s.code]"
              class="form-control"
              :class="{ 'is-invalid': ids[s.code]?.trim() && !idOf(s) }"
              :placeholder="t('metadata.picker.by_id', { site: s.name })"
              :aria-label="t('metadata.picker.by_id', { site: s.name })"
              :title="
                ids[s.code]?.trim() && !idOf(s)
                  ? t('metadata.picker.by_id_bad', { site: s.name })
                  : undefined
              "
              data-test="metadata-id"
            />
            <button
              type="submit"
              class="btn btn-outline-primary"
              :disabled="!idOf(s)"
              data-test="metadata-id-bind"
            >
              {{
                bound?.some((b) => b.source === s.code)
                  ? t('plan.verb.rebind')
                  : t('metadata.picker.bind')
              }}
            </button>
            <ExternalLink
              v-if="sourceSearchURL(s.code, q)"
              :href="sourceSearchURL(s.code, q)"
              :title="t('metadata.picker.search_on', { site: s.name })"
              >{{ t('metadata.picker.open') }}</ExternalLink
            >
          </div>
          <HelpText>{{ t('metadata.picker.by_id_help', { site: s.name }) }}</HelpText>
        </form>
      </template>
      <p v-if="error" class="small text-danger">{{ error }}</p>
      <!-- what the manga has now, and what its folder name says: a line each, open to see them -->
      <ExpandLine
        v-for="g in topGroups"
        :key="g.kind"
        class="card small mb-2 px-2 py-1"
        :data-test="g.kind === 'bound' ? 'metadata-bound-now' : 'metadata-folder'"
      >
        <template #head>
          {{
            t(g.kind === 'bound' ? 'metadata.picker.bound_label' : 'metadata.picker.folder_label')
          }}
          <MetaIDBadge v-for="i in g.ids" :key="i.source" :id="i.id" :source="i.source" />
        </template>
        <div v-for="top in g.tops" :key="top.key" class="border-top py-2">
          <MetadataCard v-if="now[top.key]" :r="now[top.key]!" :source="top.source.code">
            <button
              v-if="top.kind === 'folder'"
              class="btn btn-sm btn-outline-primary"
              data-test="metadata-pick-folder"
              @click="emit('pick', now[top.key]!, top.source, undefined)"
            >
              {{ t('metadata.picker.pick') }}
            </button>
          </MetadataCard>
          <span v-else-if="now[top.key] === null">{{
            t('metadata.picker.not_on_site', { site: top.source.name, id: top.id })
          }}</span>
          <span
            v-else
            class="spinner-border spinner-border-sm"
            role="status"
            :aria-label="t('metadata.picker.loading')"
          />
        </div>
      </ExpandLine>
      <section
        v-for="s in searches"
        :key="s.source.code"
        class="card mb-3"
        :data-test="`metadata-source-${s.source.code}`"
      >
        <div class="card-header d-flex align-items-center gap-2 py-1">
          <SiteIcon :source="s.source.code" />
          <a
            v-if="sourceSearchURL(s.source.code, q)"
            class="fw-semibold link-body-emphasis"
            :href="sourceSearchURL(s.source.code, q)"
            target="_blank"
            rel="noopener noreferrer"
            :title="t('metadata.picker.search_on', { site: s.source.name })"
            >{{ s.source.name }}</a
          >
          <span v-else class="fw-semibold">{{ s.source.name }}</span>
          <span
            v-if="s.loading"
            class="spinner-border spinner-border-sm"
            role="status"
            :aria-label="t('search.searching')"
          />
          <span v-else-if="s.results" class="badge text-bg-secondary">{{ s.results.length }}</span>
          <small
            v-if="s.source.code === 'mu'"
            class="ms-auto text-secondary"
            data-test="metadata-credit"
          >
            <i18n-t keypath="metadata.picker.data_from" scope="global"
              ><template #site
                ><a href="https://www.mangaupdates.com/" target="_blank" rel="noopener noreferrer"
                  >MangaUpdates</a
                ></template
              ></i18n-t
            >
          </small>
        </div>
        <p v-if="s.error" class="small text-danger m-2" data-test="metadata-error">{{ s.error }}</p>
        <p v-else-if="s.results && !s.results.length" class="text-secondary small m-2">
          {{ t('search.nothing_found') }}
        </p>
        <div
          v-if="s.results?.length"
          class="list-group list-group-flush"
          :class="{ 'picker-results': searches.length > 1 }"
        >
          <div
            v-for="(r, i) in s.results"
            :key="r.id"
            class="list-group-item"
            :class="{
              'top-pick': i === 0 && !r.bad && !isBound(s, r),
              'bound-pick': isBound(s, r)
            }"
            data-test="metadata-result"
          >
            <MetadataCard :r="r" :source="s.source.code">
              <template #badges>
                <span
                  v-if="isBound(s, r)"
                  class="badge text-bg-info ms-2"
                  data-test="metadata-bound"
                  >{{ t('metadata.picker.bound_now') }}</span
                >
                <MatchPill
                  class="ms-2"
                  :score="r.score"
                  :cutoff="s.source.match_score"
                  words
                  :title="r.bad ? t('metadata.picker.bad_tip') : t('metadata.picker.score_tip')"
                  data-test="metadata-score"
                />
              </template>
              <div class="d-flex flex-column gap-1">
                <button v-if="isBound(s, r)" class="btn btn-sm btn-outline-secondary" disabled>
                  {{ t('metadata.picker.bound') }}
                </button>
                <button
                  v-else
                  class="btn btn-sm btn-outline-primary"
                  :title="
                    boundOf(s)
                      ? t('metadata.picker.replaces_tip', {
                          site: s.source.name,
                          old: boundOf(s)!.id
                        })
                      : t('metadata.picker.bind_tip', { site: s.source.name, id: r.id })
                  "
                  data-test="metadata-pick"
                  @click="emit('pick', r, s.source, now['bound' + s.source.code] ?? undefined)"
                >
                  {{ boundOf(s) ? t('plan.verb.rebind') : t('metadata.picker.pick') }}
                </button>
                <ExternalLink
                  v-if="r.url"
                  :href="r.url"
                  :title="t('metadata.picker.open_on', { site: s.source.name })"
                  data-test="metadata-open"
                  >{{ t('metadata.picker.open') }}</ExternalLink
                >
                <button
                  v-if="r.partial"
                  class="btn btn-sm btn-outline-secondary"
                  :disabled="!!loadingDetails"
                  data-test="metadata-details"
                  @click="details(s, r)"
                >
                  <span
                    v-if="loadingDetails === r"
                    class="spinner-border spinner-border-sm"
                    role="status"
                    :aria-label="t('metadata.picker.loading')"
                  />
                  <template v-else>{{ t('metadata.picker.details') }}</template>
                </button>
              </div>
            </MetadataCard>
          </div>
        </div>
      </section>
    </div>
    <template v-if="$slots.options" #footer>
      <div class="d-flex flex-wrap justify-content-start small w-100" data-test="metadata-options">
        <slot name="options" />
      </div>
    </template>
  </ModalShell>
</template>

<style scoped>
/* the closest match */
.top-pick {
  background-color: var(--mg-crumb-bg);
  box-shadow: inset 3px 0 0 var(--mg-crumb-border);
}
/* the id bound now: marked like the crumbs' current step */
.bound-pick {
  background-color: var(--mg-picked-bg);
  box-shadow: inset 3px 0 0 var(--mg-picked-edge);
}
/* several sites: each takes part of the room, its results scroll (one site: the dialog does) */
.picker-results {
  max-height: 22rem;
  overflow-y: auto;
}
.picker-description :deep(p) {
  margin-bottom: 0.25em;
}
</style>
