<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'
import MatchPill from '@/components/MatchPill.vue'
import { matchText } from '@/composables/match'
import { useMetadataSources } from '@/composables/metadataSources'

// a metadata id (AniList 30583) as a badge with a menu: open it on the site, what the
// page adds (the slot: replace, unbind); the header is the id (to copy), why it's there
// (note) the tooltip; url when the page knows the site's own address. origin is the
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
}>()
const sources = useMetadataSources()
const { t } = useI18n()
const name = computed(() => sourceNames[props.source] ?? props.source)
const url = computed(() => props.url || sourceURL(props.source, props.id))
const cutoff = computed(() => sources.value[0]?.match_score ?? 0.85)
const automatic = computed(() => props.origin === 'automatic')
const unsure = computed(() => automatic.value && !props.approved)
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
  }
  return ''
})
// the manga's metadata id, not anyone's tracking (that's the trackers panel, per user)
const title = computed(() =>
  [
    t('metadata.badge.title', { site: name.value, id: props.id }),
    unsure.value ? originWhy.value : '',
    props.note
  ]
    .filter(Boolean)
    .join(' · ')
)
</script>

<template>
  <DropMenu toggle-class="badge text-bg-secondary border-0" :title="title">
    <template #toggle
      ><SiteIcon :source="source" /> {{ name }} {{ id
      }}<i v-if="star" class="bi bi-star-fill ms-1 star-gold" /><MatchPill
        v-if="unsure"
        :score="score ?? 0"
        :cutoff="cutoff"
        data-test="match-pill"
    /></template>
    <h6 class="dropdown-header user-select-all">{{ id }}</h6>
    <span
      v-if="originWhy"
      class="dropdown-item-text small text-body-secondary"
      :title="originWhy"
      data-test="binding-origin"
      >{{
        ['automatic', 'provided', 'picked'].includes(origin!)
          ? t(`metadata.origin.${origin}`)
          : origin
      }}<template v-if="automatic">
        <MatchPill class="ms-1" :score="score ?? 0" :cutoff="cutoff" words /></template
      ><template v-if="automatic && approved"> {{ t('metadata.badge.approved') }}</template></span
    >
    <a v-if="url" class="dropdown-item" :href="url" target="_blank" rel="noopener noreferrer"
      ><i class="bi bi-box-arrow-up-right me-2" />{{
        t('metadata.badge.open_on', { site: name })
      }}</a
    >
    <slot />
  </DropMenu>
</template>
