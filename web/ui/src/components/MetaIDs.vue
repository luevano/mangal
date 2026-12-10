<script setup lang="ts">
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
import { useStatus } from '@/stores/status'

export interface MetaID {
  source: string
  id: string
  // the downloads' metadata (★ when there are several)
  default?: boolean
  // where it comes from (the tooltip)
  why?: string
  // its own, so it can be unbound (not one bound on a source)
  own?: boolean
}

// a manga's metadata ids, the same badges everywhere: each a menu (open on the site, replace
// from that site, unbind), for a library manga (library: its links) or a provider's (provider
// and mangaId: its bindings). unbound: the sites without an id yet, greyed, a click binds one.
// compact: those only their icon and the link (the library list). bind(source?) opens the
// search from outside (the Bind menu)
// folder: the folder's name, its tags ([alid-N]) are offered in the search when not bound
const props = defineProps<{ ids: MetaID[]; library?: number; provider?: string; mangaId?: string; title?: string; folder?: string; unbound?: boolean; compact?: boolean }>()
const st = useStatus()
const plan = usePlan()
const sources = useMetadataSources()

const canBind = computed(() => (props.library ? st.allows('POST /v1/library/links') : !!props.provider && st.allows('PUT /v1/bindings')))
const canUnbind = computed(() => (props.library ? st.allows('POST /v1/library/links') : !!props.provider && st.allows('DELETE /v1/bindings')))
const missing = computed(() => (props.unbound && canBind.value ? sources.value.filter((s) => !props.ids.some((i) => i.source === s.code)) : []))
const name = (source: string) => sources.value.find((s) => s.code === source)?.name ?? sourceNames[source] ?? source

// the server's idTag: [<code>id-<id>]
const tags = computed(() => [...(props.folder ?? '').matchAll(/\[([a-z]+)id-([^\]]+)\]/g)].map((m) => ({ source: m[1]!, id: m[2]! })))
const open = ref(false)
const only = ref<string>()
const rename = ref(false)
const watches = ref(true)
function bind(source?: string) {
  only.value = source
  open.value = true
}
defineExpose({ bind })

function planLink(source: string, id: string, title: string, verb: string, compare?: PlanSpec['compare']) {
  if (props.library) {
    // the folder's name comes from AniList: a rename only follows its id
    const run = change('POST', '/library/links', { manga: props.library, links: { [source]: id }, rename: rename.value && source === 'al', watches: watches.value })
    plan.open({ title, verb, compare, run })
  } else if (id) {
    plan.open({ title, verb, compare, run: change('PUT', '/bindings', { provider: props.provider!, manga_id: props.mangaId!, source, id }) })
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
</script>

<template>
  <span class="d-inline-flex flex-wrap gap-1">
    <MetaIDBadge v-for="m in ids" :key="m.source + m.id" :source="m.source" :id="m.id" :star="m.default && ids.length > 1" :note="m.why" data-test="meta-badge">
      <button v-if="canBind" class="opens dropdown-item" @click="bind(m.source)"><i class="bi bi-arrow-repeat me-2" />Replace</button>
      <button v-if="canUnbind && m.own !== false" class="dropdown-item text-danger" @click="unbind(m)"><i class="bi bi-x-lg me-2" />Unbind</button>
    </MetaIDBadge>
    <button v-for="s in missing" :key="s.code" type="button" class="badge text-bg-secondary border-0 opacity-50" :title="`No ${s.name} id yet: bind one`" :data-test="`meta-unbound-${s.code}`" @click="bind(s.code)">
      <SiteIcon :source="s.code" /><template v-if="!compact"> {{ s.name }}</template> <i class="bi bi-link-45deg" />
    </button>
    <MetadataPicker :open="open" :title="`Bind ${title ?? ''}`" :query="title" :sources="only ? [only] : undefined" :bound="ids" :folder="tags" @close="open = false" @pick="picked">
      <template v-if="library" #options>
        <div v-if="!only || only === 'al'" class="form-check form-check-inline" title="The folder's name comes from AniList's title: only an AniList pick renames it">
          <input :id="`lr${library}`" v-model="rename" class="form-check-input" type="checkbox" /><label class="form-check-label" :for="`lr${library}`">rename the folder (AniList only)</label>
        </div>
        <div class="form-check form-check-inline" title="Its watches on providers that aren't its sources get the same id">
          <input :id="`lw${library}`" v-model="watches" class="form-check-input" type="checkbox" /><label class="form-check-label" :for="`lw${library}`">bind its other watches too</label>
        </div>
      </template>
    </MetadataPicker>
  </span>
</template>
