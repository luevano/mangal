<script setup lang="ts">
import { computed } from 'vue'
import { watchStates, type WatchLike } from '@/composables/watchState'

// a watch's state badges (paused, on hold, re-link, error), nothing when it's fine
const props = defineProps<{ watch: WatchLike }>()
const states = computed(() => watchStates(props.watch))
</script>

<template>
  <span v-for="s in states" :key="s.text" class="badge ms-1" :class="s.cls" :title="s.title">{{
    s.text
  }}</span>
</template>
