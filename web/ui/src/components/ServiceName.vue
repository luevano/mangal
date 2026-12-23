<script setup lang="ts">
import { computed } from 'vue'
import SiteIcon from '@/components/SiteIcon.vue'

// an account's service with its icon: its provider's, or a site the server knows by name
const props = defineProps<{ name: string; provider?: string }>()
const KNOWN = ['anilist', 'myanimelist', 'kitsu', 'mangaupdates', 'discord']
const site = computed(() => {
  const key = props.name.toLowerCase().replace(/[^a-z]/g, '')
  return KNOWN.find((k) => key.startsWith(k))
})
</script>

<template>
  <span class="text-nowrap"
    ><SiteIcon v-if="provider || site" :provider="provider" :source="site" class="me-1" />{{
      name
    }}</span
  >
</template>
