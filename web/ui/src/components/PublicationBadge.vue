<script setup lang="ts">
import { computed } from 'vue'
import { publicationLabels } from '@/composables/format'

const props = defineProps<{ status?: string | null }>()

// solid badges: their colors read the same on the light and dark themes
const classes: Record<string, string> = {
  releasing: 'text-bg-success',
  finished: 'text-bg-primary',
  hiatus: 'text-bg-warning',
  cancelled: 'text-bg-danger',
  not_yet_released: 'pub-upcoming',
  unknown: 'text-bg-secondary'
}
const key = computed(() => (props.status && props.status in classes ? props.status : 'unknown'))
</script>

<template>
  <span class="badge" :class="classes[key]" :data-status="key">{{ publicationLabels[key] }}</span>
</template>

<style scoped>
.pub-upcoming {
  color: #fff;
  background-color: var(--bs-purple);
}
</style>
