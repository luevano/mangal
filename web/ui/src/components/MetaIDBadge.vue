<script setup lang="ts">
import { computed } from 'vue'
import DropMenu from '@/components/DropMenu.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import { sourceNames, sourceURL } from '@/composables/format'

// a metadata id (AniList 30583) as a badge with a menu: open it on the site, what the
// page adds (the slot: replace, unbind), and why it's there (note) as the menu's header
const props = defineProps<{ source: string; id: string; star?: boolean; note?: string }>()
const name = computed(() => sourceNames[props.source] ?? props.source)
const url = computed(() => sourceURL(props.source, props.id))
</script>

<template>
  <DropMenu toggle-class="badge text-bg-secondary border-0" :title="note">
    <template #toggle><SiteIcon :source="source" /> {{ name }} {{ id }}<i v-if="star" class="bi bi-star-fill" /></template>
    <h6 v-if="note" class="dropdown-header text-wrap" style="max-width: 22rem">{{ note }}</h6>
    <a v-if="url" class="dropdown-item" :href="url" target="_blank" rel="noopener noreferrer"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ name }}</a>
    <slot />
  </DropMenu>
</template>
