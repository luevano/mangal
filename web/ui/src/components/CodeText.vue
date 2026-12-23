<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MangaRef } from '@/api/schemas'
import MangaChip from '@/components/MangaChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import { sourceNames } from '@/composables/format'
import { useProviders } from '@/stores/providers'
import { nested, refArgs } from '@/i18n'

// a server text sent as a code (tCode's): its args' n the plural count, the args naming a
// library manga (manga, keep, other) shown as its reference when refs has it; the server's
// English when this UI doesn't know the code
const props = defineProps<{
  code?: string
  args?: Record<string, string>
  english?: string
  refs?: MangaRef[]
  // in a warning: the volume, the manga and the readers it names stand out
  marked?: boolean
}>()
const BADGES = ['volume', 'komga', 'kavita']
const NAMES = ['title', 'chapter', 'missing']
const { te, tm } = useI18n()
const known = computed(() => !!props.code && te(props.code))
const named = computed(() => nested(props.args))
const plural = computed(() => (named.value.n !== undefined ? Number(named.value.n) : undefined))
// the arg is the id, or a reference as the server prints it ("#11 slug")
const refOf = (k: string) =>
  refArgs.includes(k)
    ? props.refs?.find((r) => String(r.id) === named.value[k]?.replace(/^#(\d+)( .*)?$/, '$1'))
    : undefined

// a metadata id is its badge: {site} {site_id} (the site's word is the badge's), AniList {anilist}
const raw = computed(() => (known.value ? String(tm(props.code!)) : ''))
const codeOf = (name?: string) =>
  Object.keys(sourceNames).find((c) => c === name || sourceNames[c] === name)
const siteID = computed(() => {
  const id = ['site_id', 'id'].find((k) => raw.value.includes(`{site} {${k}}`))
  const source = codeOf(named.value.site)
  return id && source && named.value[id] ? { key: id, source } : undefined
})
const alone = computed(
  () => raw.value.split('{site}').length === raw.value.split('{site} {').length
)
const idOf = (k: string) => {
  if (siteID.value?.key === k) return { source: siteID.value.source, unnamed: !alone.value }
  return k === 'anilist' && raw.value.includes('AniList {anilist}')
    ? { source: 'al', unnamed: true }
    : undefined
}
const providers = useProviders()
const isProvider = (v: string) => providers.list.some((p) => p.id === v)
</script>

<template>
  <i18n-t v-if="known" :keypath="code!" :plural="plural" tag="span" scope="global">
    <template v-for="(v, k) in named" :key="k" #[k]>
      <MangaChip v-if="refOf(String(k))" v-bind="refOf(String(k))!" />
      <MetaIDBadge v-else-if="idOf(String(k))" v-bind="idOf(String(k))!" :id="v" />
      <template v-else-if="k === 'site' && siteID && alone" />
      <ProviderName v-else-if="isProvider(v)" :id="v" />
      <span v-else-if="marked && BADGES.includes(String(k))" class="badge text-bg-secondary">{{
        v
      }}</span>
      <strong v-else-if="marked && NAMES.includes(String(k))">{{ v }}</strong>
      <template v-else>{{ v }}</template>
    </template>
  </i18n-t>
  <span v-else>{{ english }}</span>
</template>
