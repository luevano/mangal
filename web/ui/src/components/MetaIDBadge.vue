<script setup lang="ts">
import { computed, ref } from 'vue'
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
  // another id for the same site on this manga (its sources disagree)
  conflict?: boolean
  // only the site in the badge, its id in the menu (a manga's own row of links; plans
  // comparing ids show them)
  hideId?: boolean
  // an icon kept right before it (whose links these are), wrapping with it
  lead?: { icon: string; title: string; test: string }
}>()
const sources = useMetadataSources()
// the id to the clipboard (the badge shows only the site), a check a moment after
const copied = ref(false)
async function copy() {
  try {
    await navigator.clipboard.writeText(props.id)
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    // not over plain HTTP off localhost: it's selectable by hand
  }
}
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
    <i
      v-if="lead"
      class="bi text-secondary"
      :class="lead.icon"
      :title="lead.title"
      :data-test="lead.test"
    />
    <DropMenu toggle-class="badge text-bg-secondary border-0" :title="title">
      <template #toggle
        ><SiteIcon :source="source" /> {{ name }}<template v-if="!hideId"> {{ id }}</template
        ><i v-if="star" class="bi bi-star-fill ms-1 star-gold" /><i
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
      <div class="dropdown-header d-flex align-items-center gap-1" data-test="meta-id">
        {{ t('metadata.badge.id') }}<span class="user-select-all text-body">{{ id }}</span
        ><button
          type="button"
          class="btn btn-link btn-sm p-0 ms-1"
          :title="t('metadata.badge.copy')"
          :aria-label="t('metadata.badge.copy')"
          data-test="copy-id"
          @click="copy"
        >
          <i class="bi" :class="copied ? 'bi-clipboard-check' : 'bi-clipboard'" />
        </button>
      </div>
      <hr class="dropdown-divider" />
      <span
        v-if="originWhy"
        class="dropdown-item-text small text-body-secondary"
        :title="originWhy"
        data-test="binding-origin"
        >{{
          ['automatic', 'provided', 'picked', 'folder'].includes(origin!)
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
  </span>
</template>

<style scoped>
.origin-mark {
  opacity: 0.7;
}
</style>
