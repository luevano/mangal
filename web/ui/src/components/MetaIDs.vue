<script lang="ts">
import { t as tg } from '@/i18n'
// the default's tooltip: picked (primary) or the order's
export function defaultWhy(primary: boolean) {
  return tg(primary ? 'metadata.default_why_primary' : 'metadata.default_why_order')
}
</script>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { fetchJSON } from '@/api/client'
import { change } from '@/api/changes'
import type { ApplyFields, ChangeResponse, MetadataResult, MetadataSource } from '@/api/schemas'
import LinksLead from '@/components/LinksLead.vue'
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
  // found by a search, not saved: what adding or downloading the manga would bind
  proposed?: boolean
  // its own, so it can be unbound (not one bound on a source)
  own?: boolean
  // the binding's origin (picked, provided, automatic), an automatic one's score and
  // whether a person approved it
  origin?: string
  score?: number
  approved?: boolean
  // another id for the same site on this manga (its sources disagree)
  conflict?: boolean
}

// a manga's metadata ids, the same badges everywhere: each a menu (open on the site, replace
// from that site, unbind), for a library manga (library: its links) or a provider's (provider
// and mangaId: its bindings). unbound: the sites without an id yet, greyed, a click binds one.
// compact: those only their icon and the link (the library list). bind(source?) opens the
// search from outside
// folder: the folder's name, its tags ([alid-N]) are offered in the search when not bound
const props = defineProps<{
  ids: MetaID[]
  library?: number
  provider?: string
  mangaId?: string
  title?: string
  folder?: string
  unbound?: boolean
  compact?: boolean
  // whose links these are, an icon first: the library manga's or an online manga's
  scope?: 'library' | 'online'
  // chosen before it's saved (Add to library): a change is handed on, nothing planned
  local?: boolean
}>()
const emit = defineEmits<{
  set: [result: MetadataResult, primary: boolean]
  unset: [source: string]
  approve: [source: string]
  primary: [source: string]
}>()
const { t } = useI18n()
const st = useStatus()
const plan = usePlan()
const sources = useMetadataSources()

const canBind = computed(
  () =>
    props.local ||
    (props.library
      ? st.allows('POST /v1/library/links')
      : !!props.provider && st.allows('PUT /v1/bindings'))
)
const canApprove = computed(
  () =>
    props.local || ((!!props.library || !!props.provider) && st.allows('POST /v1/bindings/approve'))
)
const canUnbind = computed(
  () =>
    props.local ||
    (props.library
      ? st.allows('POST /v1/library/links')
      : !!props.provider && st.allows('DELETE /v1/bindings'))
)
const missing = computed(() =>
  props.unbound && canBind.value
    ? sources.value.filter((s) => !props.ids.some((i) => i.source === s.code))
    : []
)
// a site the server doesn't ask (Anime-Planet, an id MangaDex gives) is only a link
const asked = (source: string) =>
  !sources.value.length || sources.value.some((s) => s.code === source)
// the ids it has: a proposed one isn't bound yet
const bound = computed(() => props.ids.filter((i) => !i.proposed))
const name = (source: string) =>
  sources.value.find((s) => s.code === source)?.name ?? sourceNames[source] ?? source

// the server's idTag: [<code>id-<id>]
const tags = computed(() =>
  [...(props.folder ?? '').matchAll(/\[([a-z]+)id-([^\]]+)\]/g)].map((m) => ({
    source: m[1]!,
    id: m[2]!
  }))
)
const open = ref(false)
const only = ref<string>()
const rename = ref(true)
const watches = ref(true)
const primary = ref(false)
// the page knows which one's the primary (the library list doesn't: no primary there)
const knowsPrimary = computed(() => props.ids.some((i) => i.default !== undefined))
// binding (replacing) the source that's already the primary: it stays it
const isPrimary = computed(
  () => !!only.value && props.ids.some((i) => i.default && i.source === only.value)
)
function bind(source?: string) {
  only.value = source
  primary.value = isPrimary.value
  open.value = true
}
defineExpose({ bind })

// makePrimary: the source becomes the primary one (the plan says what follows: the downloads'
// metadata, the folder's new name)
function planLink(
  source: string,
  id: string,
  title: string,
  verb: string,
  compare?: PlanSpec['compare'],
  makePrimary = false
) {
  const prim = makePrimary || primary.value
  const close = () => (open.value = false)
  if (props.library) {
    // the folder's name follows the primary's metadata: the server renames only when it changes
    // the same id again binds it on every source, which the primary needs
    const run = change('POST', '/library/links', {
      manga: props.library,
      links: { [source]: id },
      rename: makePrimary || rename.value,
      watches: !makePrimary && watches.value,
      primary: prim && id ? source : undefined
    })
    // the primary's metadata changing: the files still say the old one (not rewritten by itself)
    const primaryChanges =
      prim ||
      !props.ids.some((i) => i.default) ||
      props.ids.some((i) => i.default && i.source === source)
    const next =
      primaryChanges && st.allows('POST /v1/library/rewrite-metadata')
        ? { hint: t('metadata.rewrite_hint'), spec: rewriteMetadata([props.library], props.title) }
        : undefined
    plan.open({ title, verb, compare, run, next, close })
  } else if (id) {
    plan.open({
      close,
      title,
      verb,
      compare,
      run: change('PUT', '/bindings', {
        provider: props.provider!,
        manga_id: props.mangaId!,
        source,
        id,
        primary: prim || undefined
      })
    })
  } else {
    plan.open({
      title,
      verb,
      run: async (apply: boolean, fields: ApplyFields) => {
        const q = new URLSearchParams({
          provider: props.provider!,
          manga_id: props.mangaId!,
          source
        })
        if (apply) {
          q.set('apply', '1')
          if (fields.expect) q.set('expect', fields.expect)
        }
        return (await fetchJSON<ChangeResponse>(`/api/v1/bindings?${q}`, { method: 'DELETE' })).data
      }
    })
  }
}
const pickerTitle = computed(() => {
  const args = { title: props.title ?? '', site: name(only.value ?? '') }
  if (!only.value) return t('metadata.title.bind_manga', args)
  return bound.value.some((i) => i.source === only.value)
    ? t('metadata.title.replace_manga', args)
    : t('metadata.title.bind_manga_to', args)
})
function picked(r: MetadataResult, src: MetadataSource, before?: MetadataResult) {
  if (props.local) {
    open.value = false
    emit('set', r, primary.value)
    return
  }
  const current = bound.value.find((i) => i.source === r.source)
  planLink(
    r.source,
    r.id,
    current
      ? t(r.title ? 'metadata.title.replace' : 'metadata.title.replace_untitled', {
          site: src.name,
          old: current.id,
          id: r.id,
          title: r.title
        })
      : t('metadata.title.bind', { site: src.name, id: r.id, title: r.title || props.title || '' }),
    t(current ? 'plan.verb.rebind' : 'plan.verb.bind'),
    // an id typed by hand has no card to compare
    r.title ? { source: r.source, had: !!current, before, after: r } : undefined
  )
}
function unbind(m: MetaID) {
  if (props.local) return emit('unset', m.source)
  planLink(
    m.source,
    '',
    t('metadata.title.unbind', { site: name(m.source), id: m.id }),
    t('plan.verb.unbind')
  )
}
function bindProposed(m: MetaID) {
  planLink(
    m.source,
    m.id,
    t('metadata.title.bind', { site: name(m.source), id: m.id, title: props.title ?? '' }),
    t('plan.verb.bind')
  )
}
function approve(m: MetaID) {
  if (props.local) return emit('approve', m.source)
  const target = props.library
    ? { manga: props.library }
    : { provider: props.provider!, manga_id: props.mangaId! }
  plan.open({
    title: t('metadata.title.approve', { site: name(m.source), id: m.id }),
    verb: t('plan.verb.approve'),
    run: change('POST', '/bindings/approve', { ...target, source: m.source })
  })
}
function makePrimary(m: MetaID) {
  if (props.local) return emit('primary', m.source)
  planLink(
    m.source,
    m.id,
    t('metadata.title.make_primary', { site: name(m.source), id: m.id }),
    t('plan.verb.make_primary'),
    undefined,
    true
  )
}
</script>

<template>
  <span class="meta-ids d-inline-flex flex-wrap gap-1">
    <LinksLead
      v-if="scope && !ids.length"
      :scope="scope"
      :title="title"
      :bindable="canBind"
      @bind="bind()"
    />
    <MetaIDBadge
      v-for="(m, i) in ids"
      :key="m.source + m.id"
      :source="m.source"
      :id="m.id"
      :star="m.default && ids.length > 1"
      :note="m.why"
      :origin="m.origin"
      :score="m.score"
      :approved="m.approved"
      :conflict="m.conflict"
      :proposed="m.proposed"
      :menu="canBind || canApprove || canUnbind"
      data-test="meta-badge"
    >
      <template v-if="i === 0 && scope" #lead
        ><LinksLead :scope="scope" :title="title" :bindable="canBind" @bind="bind()"
      /></template>
      <template v-if="asked(m.source)">
        <button
          v-if="canBind && m.proposed"
          class="opens dropdown-item"
          data-test="bind-proposed"
          @click="bindProposed(m)"
        >
          <i class="bi bi-link-45deg me-2" />{{ t('plan.verb.bind') }}
        </button>
        <button
          v-if="canApprove && !m.proposed && m.origin === 'automatic' && !m.approved"
          class="dropdown-item"
          :class="{ opens: !local }"
          data-test="approve"
          @click="approve(m)"
        >
          <i class="bi bi-check2-circle me-2" />{{ t('plan.verb.approve') }}
        </button>
        <button v-if="canBind" class="opens dropdown-item" @click="bind(m.source)">
          <i class="bi bi-arrow-repeat me-2" />{{ t('plan.verb.rebind') }}
        </button>
        <button
          v-if="canBind && knowsPrimary && !m.default"
          class="dropdown-item"
          :class="{ opens: !local }"
          data-test="make-primary"
          @click="makePrimary(m)"
        >
          <i class="bi bi-star me-2" />{{ t('plan.verb.make_primary') }}
        </button>
        <span
          v-else-if="canBind && knowsPrimary"
          class="dropdown-item disabled"
          :title="m.why"
          data-test="is-primary"
          ><i class="bi bi-star-fill me-2 star-gold" />{{ t('metadata.menu.the_primary') }}</span
        >
        <hr v-if="canUnbind && !m.proposed && m.own !== false" class="dropdown-divider" />
        <button
          v-if="canUnbind && !m.proposed && m.own !== false"
          class="dropdown-item text-danger"
          :class="{ opens: !local }"
          @click="unbind(m)"
        >
          <i class="bi bi-x-lg me-2" />{{ t('plan.verb.unbind') }}
        </button>
      </template>
    </MetaIDBadge>
    <button
      v-for="s in missing"
      :key="s.code"
      type="button"
      class="badge text-bg-secondary border-0 opacity-50"
      :title="t('metadata.unbound_title', { site: s.name })"
      :data-test="`meta-unbound-${s.code}`"
      @click="bind(s.code)"
    >
      <SiteIcon :source="s.code" /><template v-if="!compact"> {{ s.name }}</template>
      <i class="bi bi-link-45deg" />
    </button>
    <MetadataPicker
      :open="open"
      :title="pickerTitle"
      :query="title"
      :sources="only ? [only] : undefined"
      :bound="bound"
      :folder="tags"
      @close="open = false"
      @pick="picked"
    >
      <template #options>
        <div
          class="form-check form-check-inline"
          :title="
            isPrimary ? t('metadata.options.primary_already') : t('metadata.options.primary_why')
          "
        >
          <input
            :id="`lp${library ?? mangaId}`"
            v-model="primary"
            class="form-check-input"
            type="checkbox"
            :disabled="isPrimary"
            data-test="bind-primary"
          /><label class="form-check-label" :for="`lp${library ?? mangaId}`">{{
            t('metadata.options.primary')
          }}</label>
        </div>
        <template v-if="library">
          <div class="form-check form-check-inline" :title="t('metadata.options.rename_why')">
            <input
              :id="`lr${library}`"
              v-model="rename"
              class="form-check-input"
              type="checkbox"
            /><label class="form-check-label" :for="`lr${library}`">{{
              t('metadata.options.rename')
            }}</label>
          </div>
          <div class="form-check form-check-inline" :title="t('metadata.options.watches_why')">
            <input
              :id="`lw${library}`"
              v-model="watches"
              class="form-check-input"
              type="checkbox"
            /><label class="form-check-label" :for="`lw${library}`">{{
              t('metadata.options.watches')
            }}</label>
          </div>
        </template>
      </template>
    </MetadataPicker>
  </span>
</template>
