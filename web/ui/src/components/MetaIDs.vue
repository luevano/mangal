<script lang="ts">
// the default's tooltip: picked (primary) or the order's
export function defaultWhy(primary: boolean) {
  return primary
    ? "the primary (picked): the downloads' metadata and the folder name follow it"
    : "the default (first of AniList, Kitsu, MyAnimeList): the downloads' metadata and the folder name follow it"
}
</script>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { fetchJSON } from '@/api/client'
import { change } from '@/api/changes'
import type { ApplyFields, ChangeResponse, MetadataResult, MetadataSource } from '@/api/schemas'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { useMetadataSources } from '@/composables/metadataSources'
import { sourceNames } from '@/composables/format'
import { usePlan, type PlanSpec } from '@/stores/plan'
import { rewriteMetadata } from '@/composables/rewriteMetadata'
import { useStatus } from '@/stores/status'

export interface MetaID {
  source: string
  id: string
  // the downloads' metadata and the folder name (★ when there are several)
  default?: boolean
  // picked as the default over the order (else the order's)
  primary?: boolean
  // where it comes from (the tooltip)
  why?: string
  // its own, so it can be unbound (not one bound on a source)
  own?: boolean
  // the binding's origin (picked, provided, automatic), an automatic one's score and
  // whether a person approved it
  origin?: string
  score?: number
  approved?: boolean
}

// a manga's metadata ids, the same badges everywhere: each a menu (open on the site, replace
// from that site, unbind), for a library manga (library: its links) or a provider's (provider
// and mangaId: its bindings). unbound: the sites without an id yet, greyed, a click binds one.
// compact: those only their icon and the link (the library list). bind(source?) opens the
// search from outside (the Bind menu)
// folder: the folder's name, its tags ([alid-N]) are offered in the search when not bound
const props = defineProps<{ ids: MetaID[]; library?: number; provider?: string; mangaId?: string; title?: string; folder?: string; unbound?: boolean; compact?: boolean }>()
const { t } = useI18n()
const st = useStatus()
const plan = usePlan()
const sources = useMetadataSources()

const canBind = computed(() => (props.library ? st.allows('POST /v1/library/links') : !!props.provider && st.allows('PUT /v1/bindings')))
const canApprove = computed(() => (!!props.library || !!props.provider) && st.allows('POST /v1/bindings/approve'))
const canUnbind = computed(() => (props.library ? st.allows('POST /v1/library/links') : !!props.provider && st.allows('DELETE /v1/bindings')))
const missing = computed(() => (props.unbound && canBind.value ? sources.value.filter((s) => !props.ids.some((i) => i.source === s.code)) : []))
const name = (source: string) => sources.value.find((s) => s.code === source)?.name ?? sourceNames[source] ?? source

// the server's idTag: [<code>id-<id>]
const tags = computed(() => [...(props.folder ?? '').matchAll(/\[([a-z]+)id-([^\]]+)\]/g)].map((m) => ({ source: m[1]!, id: m[2]! })))
const open = ref(false)
const only = ref<string>()
const rename = ref(true)
const watches = ref(true)
const primary = ref(false)
// the page knows which one's the primary (the library list doesn't: no primary there)
const knowsPrimary = computed(() => props.ids.some((i) => i.default !== undefined))
// binding (replacing) the source that's already the primary: it stays it
const isPrimary = computed(() => !!only.value && props.ids.some((i) => i.default && i.source === only.value))
function bind(source?: string) {
  only.value = source
  primary.value = isPrimary.value
  open.value = true
}
defineExpose({ bind })

// makePrimary: the source becomes the primary one (the plan says what follows: the downloads'
// metadata, the folder's new name)
function planLink(source: string, id: string, title: string, verb: string, compare?: PlanSpec['compare'], makePrimary = false) {
  const prim = makePrimary || primary.value
  if (props.library) {
    // the folder's name follows the primary's metadata: the server renames only when it changes
    // the same id again binds it on every source, which the primary needs
    const run = change('POST', '/library/links', { manga: props.library, links: { [source]: id }, rename: makePrimary || rename.value, watches: !makePrimary && watches.value, primary: prim && id ? source : undefined })
    // the primary's metadata changing: the files still say the old one (not rewritten by itself)
    const primaryChanges = prim || !props.ids.some((i) => i.default) || props.ids.some((i) => i.default && i.source === source)
    const next = primaryChanges && st.allows('POST /v1/library/rewrite-metadata') ? { hint: "The files' metadata (ComicInfo.xml, series.json, cover) still says the old one:", spec: rewriteMetadata([props.library], props.title) } : undefined
    plan.open({ title, verb, compare, run, next })
  } else if (id) {
    plan.open({ title, verb, compare, run: change('PUT', '/bindings', { provider: props.provider!, manga_id: props.mangaId!, source, id, primary: prim || undefined }) })
  } else {
    plan.open({
      title,
      verb,
      run: async (apply: boolean, fields: ApplyFields) => {
        const q = new URLSearchParams({ provider: props.provider!, manga_id: props.mangaId!, source })
        if (apply) {
          q.set('apply', '1')
          if (fields.expect) q.set('expect', fields.expect)
        }
        return (await fetchJSON<ChangeResponse>(`/api/v1/bindings?${q}`, { method: 'DELETE' })).data
      }
    })
  }
}
function picked(r: MetadataResult, src: MetadataSource, before?: MetadataResult) {
  open.value = false
  const current = props.ids.find((i) => i.source === r.source)
  planLink(
    r.source,
    r.id,
    `${current ? `Replace ${src.name} ${current.id} with ${r.id}` : `Bind to ${src.name} ${r.id}`}: ${r.title}`,
    current ? 'Replace' : 'Bind',
    { source: r.source, had: !!current, before, after: r }
  )
}
function unbind(m: MetaID) {
  planLink(m.source, '', `Unbind ${name(m.source)} ${m.id}`, 'Unbind')
}
function approve(m: MetaID) {
  const target = props.library ? { manga: props.library } : { provider: props.provider!, manga_id: props.mangaId! }
  plan.open({ title: `Approve ${name(m.source)} ${m.id}`, verb: t('plan.verb.approve'), run: change('POST', '/bindings/approve', { ...target, source: m.source }) })
}
function makePrimary(m: MetaID) {
  planLink(m.source, m.id, `Make ${name(m.source)} ${m.id} the primary`, 'Make primary', undefined, true)
}
</script>

<template>
  <span class="d-inline-flex flex-wrap gap-1">
    <MetaIDBadge v-for="m in ids" :key="m.source + m.id" :source="m.source" :id="m.id" :star="m.default && ids.length > 1" :note="m.why" :origin="m.origin" :score="m.score" :approved="m.approved" data-test="meta-badge">
      <button v-if="canApprove && m.origin === 'automatic' && !m.approved" class="opens dropdown-item" data-test="approve" @click="approve(m)">
        <i class="bi bi-check2-circle me-2" />Approve
      </button>
      <button v-if="canBind" class="opens dropdown-item" @click="bind(m.source)"><i class="bi bi-arrow-repeat me-2" />Replace</button>
      <button v-if="canBind && knowsPrimary && !m.default" class="dropdown-item" data-test="make-primary" @click="makePrimary(m)">
        <i class="bi bi-star me-2" />Make primary
      </button>
      <span v-else-if="canBind && knowsPrimary" class="dropdown-item disabled" :title="m.why" data-test="is-primary"><i class="bi bi-star-fill me-2" />The primary</span>
      <button v-if="canUnbind && m.own !== false" class="dropdown-item text-danger" @click="unbind(m)"><i class="bi bi-x-lg me-2" />Unbind</button>
    </MetaIDBadge>
    <button v-for="s in missing" :key="s.code" type="button" class="badge text-bg-secondary border-0 opacity-50" :title="`No ${s.name} id yet: bind one`" :data-test="`meta-unbound-${s.code}`" @click="bind(s.code)">
      <SiteIcon :source="s.code" /><template v-if="!compact"> {{ s.name }}</template> <i class="bi bi-link-45deg" />
    </button>
    <MetadataPicker :open="open" :title="`Bind ${title ?? ''}`" :query="title" :sources="only ? [only] : undefined" :bound="ids" :folder="tags" @close="open = false" @pick="picked">
      <template #options>
        <div
          class="form-check form-check-inline"
          :title="isPrimary ? 'It\'s the primary already: it stays it' : 'The primary\'s metadata is the downloads\' (ComicInfo.xml, series.json) and the folder name\'s; else the first of AniList, Kitsu, MyAnimeList'"
        >
          <input :id="`lp${library ?? mangaId}`" v-model="primary" class="form-check-input" type="checkbox" :disabled="isPrimary" data-test="bind-primary" /><label class="form-check-label" :for="`lp${library ?? mangaId}`">make it the primary</label>
        </div>
        <template v-if="library">
          <div class="form-check form-check-inline" title="The folder's name follows the primary's metadata: renamed when it changes, the plan shows the new name">
            <input :id="`lr${library}`" v-model="rename" class="form-check-input" type="checkbox" /><label class="form-check-label" :for="`lr${library}`">rename the folder</label>
          </div>
          <div class="form-check form-check-inline" title="Its watches on providers it isn't linked to get the same id">
            <input :id="`lw${library}`" v-model="watches" class="form-check-input" type="checkbox" /><label class="form-check-label" :for="`lw${library}`">bind its other watches too</label>
          </div>
        </template>
      </template>
    </MetadataPicker>
  </span>
</template>
