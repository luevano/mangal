<script setup lang="ts">
import { computed } from 'vue'

// a job's progress bar, from its part (0..1) or done of total
const props = defineProps<{ part?: number; done?: number; total?: number }>()
const pct = computed(() =>
  Math.round((props.part ?? (props.total ? (props.done ?? 0) / props.total : 0)) * 100)
)
</script>

<template>
  <div
    class="progress progress-thin"
    role="progressbar"
    :aria-valuenow="pct"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div class="progress-bar" :style="{ width: `${pct}%` }" />
  </div>
</template>
