<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DropMenu from '@/components/DropMenu.vue'
import LinkBadge from '@/components/LinkBadge.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'
import MatchPill from '@/components/MatchPill.vue'
import MenuHead from '@/components/MenuHead.vue'
import { matchText } from '@/composables/match'
import { useMetadataSources } from '@/composables/metadataSources'

// a metadata id (AniList 30583) as a badge: a link to the site, or with menu a menu: open it on
// the site, what the page adds (the slot: replace, unbind), its header the id (to copy); why it's
// there (note) is the tooltip; url when the page knows the site's own address. origin is the
// binding's (picked, provided, automatic): an automatic one nobody approved shows its
// score inside the badge, coloured by how far it is from the server's cutoff
const props = defineProps<{
  source: string
  id: string
  star?: boolean
  note?: string
  url?: string
  origin?: string
  score?: number
  approved?: boolean
  // another id for the same site on this manga (its sources disagree)
  conflict?: boolean
  // there is more to do than open it (the slot): a menu, the id inside; else the id is in
  // the badge, with a copy button and the site's page (LinkBadge)
  menu?: boolean
  // its site is named right before it: the icon only
  unnamed?: boolean
  // found by a search, not saved: outlined
  proposed?: boolean
}>()
const sources = useMetadataSources()
const { t } = useI18n()
const name = computed(() => sourceNames[props.source] ?? props.source)
const url = computed(() => props.url || sourceURL(props.source, props.id))
const cutoff = computed(() => sources.value[0]?.match_score ?? 0.85)
const automatic = computed(() => props.origin === 'automatic')
const unsure = computed(() => automatic.value && !props.approved)
// where it came from, a small mark in the badge (an unapproved match shows its score instead)
const ORIGIN_ICONS: Record<string, string> = {
  picked: 'bi-person-check',
  provided: 'bi-box-arrow-in-down',
  folder: 'bi-folder2'
}
const originIcon = computed(() =>
  automatic.value ? (props.approved ? 'bi-check2' : '') : (ORIGIN_ICONS[props.origin ?? ''] ?? '')
)
// the menu's first line: "picked id", "automatic id" (its score after it), "id from the folder"
const headLabel = computed(() =>
  ['automatic', 'provided', 'picked', 'folder'].includes(props.origin ?? '')
    ? t(`metadata.badge.head_${props.origin}`, { site: name.value })
    : t('metadata.badge.head', { site: name.value })
)
const originWhy = computed(() => {
  switch (props.origin) {
    case 'automatic': {
      const match = matchText(props.score ?? 0)
      return t(
        props.approved ? 'metadata.origin.automatic_approved' : 'metadata.origin.automatic_approve',
        { match }
      )
    }
    case 'provided':
      return t('metadata.origin.provided_why')
    case 'picked':
      return t('metadata.origin.picked_why')
    case 'folder':
      return t('metadata.origin.folder_why')
  }
  return ''
})
// the manga's metadata id, not anyone's tracking (that's the trackers panel, per user)
const title = computed(() =>
  [
    t('metadata.badge.title', { site: name.value, id: props.id }),
    props.conflict ? t('metadata.conflict') : '',
    originWhy.value,
    props.note
  ]
    .filter(Boolean)
    .join(' · ')
)
</script>

<template>
  <span class="d-inline-flex align-items-center gap-1">
    <!-- kept right before it, wrapping with it (whose links these are) -->
    <slot name="lead" />
    <LinkBadge
      v-if="!menu"
      :value="id"
      :title="title"
      :url="url || undefined"
      :copy-label="t('metadata.badge.copy')"
      :open-label="t('metadata.badge.open_on', { site: name })"
      ><SiteIcon :source="source" /><span v-if="!unnamed">{{ name }}</span
      ><template #extra
        ><i v-if="star" class="bi bi-star-fill star-gold" /><MatchPill
          v-if="unsure"
          :score="score ?? 0"
          :cutoff="cutoff"
          data-test="match-pill" /></template
    ></LinkBadge>
    <DropMenu
      v-else
      :toggle-class="
        proposed
          ? 'badge bg-transparent text-body-secondary proposed'
          : 'badge text-bg-secondary border-0'
      "
      :title="title"
    >
      <template #toggle
        ><SiteIcon :source="source" /> {{ name
        }}<i v-if="star" class="bi bi-star-fill ms-1 star-gold" /><i
          v-if="originIcon"
          class="bi ms-1 origin-mark"
          :class="originIcon"
          data-test="origin-mark" /><i
          v-if="conflict"
          class="bi bi-exclamation-triangle-fill ms-1 text-warning"
          data-test="conflict-mark" /><MatchPill
          v-if="unsure"
          :score="score ?? 0"
          :cutoff="cutoff"
          data-test="match-pill"
      /></template>
      <!-- what it is (where it came from), the id to copy -->
      <MenuHead
        :label="headLabel"
        :label-title="originWhy || undefined"
        :value="id"
        :copy-label="t('metadata.badge.copy')"
        ><template v-if="automatic">
          <MatchPill class="ms-1" :score="score ?? 0" :cutoff="cutoff" words /></template
        ><template v-if="automatic && approved">
          {{ t('metadata.badge.approved') }}</template
        ></MenuHead
      >
      <a v-if="url" class="dropdown-item" :href="url" target="_blank" rel="noopener noreferrer"
        ><i class="bi bi-box-arrow-up-right me-2" />{{
          t('metadata.badge.open_on', { site: name })
        }}</a
      >
      <slot />
    </DropMenu>
  </span>
</template>

<style scoped>
:deep(.proposed) {
  border: 1px dashed currentColor;
}
.origin-mark {
  opacity: 0.7;
}
</style>
