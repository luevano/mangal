<script setup lang="ts">
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'
import { matchLevel, percent } from '@/composables/match'
import { useMetadataSources } from '@/composables/metadataSources'

// a metadata id (AniList 30583) as a badge with a menu: open it on the site, what the
// page adds (the slot: replace, unbind); the header is the id (to copy), why it's there
// (note) the tooltip; url when the page knows the site's own address. origin is the
// binding's (picked, provided, automatic): an automatic one nobody approved shows its
// score inside the badge, coloured by how far it is from the server's cutoff
const props = defineProps<{ source: string; id: string; star?: boolean; note?: string; url?: string; origin?: string; score?: number; approved?: boolean }>()
const sources = useMetadataSources()
const name = computed(() => sourceNames[props.source] ?? props.source)
const url = computed(() => props.url || sourceURL(props.source, props.id))
const cutoff = computed(() => sources.value[0]?.match_score ?? 0.85)
const automatic = computed(() => props.origin === 'automatic')
const unsure = computed(() => automatic.value && !props.approved)
const level = computed(() => matchLevel(props.score ?? 0, cutoff.value))
const originWhy = computed(() => {
  switch (props.origin) {
    case 'automatic': {
      const p = percent(props.score ?? 0)
      if (props.approved) return `a search's ${p} match, approved`
      return (props.score ?? 0) < cutoff.value
        ? `a search's ${p} match, under the ${percent(cutoff.value)} the server trusts: it needs review`
        : `a search's ${p} match: approve it if it's right`
    }
    case 'provided':
      return 'the id the provider gives for its manga'
    case 'picked':
      return 'picked by a person'
  }
  return ''
})
// the manga's metadata id, not anyone's tracking (that's the trackers panel, per user)
const title = computed(() =>
  [`${name.value} ${props.id}: the manga's metadata id, the same for every user`, unsure.value ? originWhy.value : '', props.note].filter(Boolean).join(' · ')
)
</script>

<template>
  <DropMenu toggle-class="badge text-bg-secondary border-0" :title="title">
    <template #toggle
      ><SiteIcon :source="source" /> {{ name }} {{ id }}<i v-if="star" class="bi bi-star-fill" /><span v-if="unsure" :class="['match-pill', `match-${level}`]" data-test="match-pill">{{
        percent(score ?? 0)
      }}</span></template
    >
    <h6 class="dropdown-header user-select-all">{{ id }}</h6>
    <span v-if="originWhy" class="dropdown-item-text small text-body-secondary" :title="originWhy" data-test="binding-origin"
      >{{ origin }}<template v-if="automatic"> <span :class="['match-pill', `match-${level}`]">{{ percent(score ?? 0) }}</span></template
      ><template v-if="automatic && approved"> · approved</template></span
    >
    <a v-if="url" class="dropdown-item" :href="url" target="_blank" rel="noopener noreferrer"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ name }}</a>
    <slot />
  </DropMenu>
</template>
