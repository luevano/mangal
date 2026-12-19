<script setup lang="ts">
import { ref, watch } from 'vue'

// a cover, the same box whether it loads or not: a placeholder when there's none or it fails
const props = defineProps<{ src?: string; size: 'thumb' | 'card' | 'large' | 'pick' }>()
const failed = ref(false)
watch(
  () => props.src,
  () => (failed.value = false)
)
const cls = { thumb: 'cover-thumb', card: 'cover-card', large: 'cover-large', pick: 'cover-pick' }
</script>

<template>
  <img
    v-if="src && !failed"
    :src="src"
    :class="cls[size]"
    loading="lazy"
    alt=""
    @error="failed = true"
  />
  <div
    v-else
    :class="cls[size]"
    class="d-flex align-items-center justify-content-center text-secondary"
    aria-hidden="true"
  >
    <i class="bi bi-image" :class="{ 'fs-2': size === 'card' || size === 'large' }" />
  </div>
</template>
