<script setup lang="ts">
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'

// a metadata id (AniList 30583) as a badge with a menu: open it on the site, what the
// page adds (the slot: replace, unbind); the header is the id (to copy), why it's there
// (note) the tooltip; url when the page knows the site's own address
const props = defineProps<{ source: string; id: string; star?: boolean; note?: string; url?: string }>()
const name = computed(() => sourceNames[props.source] ?? props.source)
const url = computed(() => props.url || sourceURL(props.source, props.id))
// the manga's metadata id, not anyone's tracking (that's the trackers panel, per user)
const title = computed(() => `${name.value} ${props.id}: the manga's metadata id, the same for every user${props.note ? ` · ${props.note}` : ''}`)
</script>

<template>
  <DropMenu toggle-class="badge text-bg-secondary border-0" :title="title">
    <template #toggle><SiteIcon :source="source" /> {{ name }} {{ id }}<i v-if="star" class="bi bi-star-fill" /></template>
    <h6 class="dropdown-header user-select-all">{{ id }}</h6>
    <a v-if="url" class="dropdown-item" :href="url" target="_blank" rel="noopener noreferrer"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ name }}</a>
    <slot />
  </DropMenu>
</template>
