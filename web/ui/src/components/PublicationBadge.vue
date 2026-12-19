<script setup lang="ts">
import { computed } from 'vue'
import { publicationLabels } from '@/composables/format'

// dates: the publication run (or year), a lighter badge of the status' color before it; from:
// the metadata site both come from when not the page's own (AniList on a provider's manga)
const props = defineProps<{
  status?: string | null
  dates?: string | number | null
  from?: string | null
}>()

// solid badges: their colors read the same on the light and dark themes
const classes: Record<string, string> = {
  releasing: 'text-bg-success',
  finished: 'text-bg-primary',
  hiatus: 'text-bg-warning',
  cancelled: 'text-bg-danger',
  not_yet_released: 'pub-upcoming',
  unknown: 'text-bg-secondary'
}
const colors: Record<string, string> = {
  releasing: 'var(--bs-success)',
  finished: 'var(--bs-primary)',
  hiatus: 'var(--bs-warning)',
  cancelled: 'var(--bs-danger)',
  not_yet_released: 'var(--bs-purple)',
  unknown: 'var(--bs-secondary)'
}
const key = computed(() => (props.status && props.status in classes ? props.status : 'unknown'))
</script>

<template>
  <span
    v-if="dates"
    class="badge pub-dates"
    :style="{ '--pub-color': colors[key] }"
    :title="from ? `Published (from ${from})` : 'Published (the metadata)'"
    data-test="publication-run"
    ><i class="bi bi-calendar3" /> {{ dates }}</span
  >
  <span
    class="badge"
    :class="classes[key]"
    :data-status="key"
    :title="from ? `From ${from}` : undefined"
    >{{ publicationLabels[key] }}</span
  >
</template>

<style scoped>
.pub-upcoming {
  color: #fff;
  background-color: var(--bs-purple);
}
.pub-dates {
  color: #111;
  background-color: color-mix(in srgb, var(--pub-color) 45%, white);
}
</style>
