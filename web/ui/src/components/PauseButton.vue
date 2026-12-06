<script setup lang="ts">
// pause / resume, the same look everywhere; compact is the icon alone (a table row's)
defineProps<{ paused: boolean; compact?: boolean; disabled?: boolean }>()
defineEmits<{ toggle: [] }>()
</script>

<template>
  <button
    type="button"
    class="btn btn-sm"
    :class="compact ? 'btn-link py-0' : 'btn-outline-secondary'"
    :disabled="disabled"
    :title="paused ? 'Resume' : 'Pause'"
    data-test="pause"
    @click="$emit('toggle')"
  >
    <i class="bi" :class="[paused ? 'bi-play-circle' : 'bi-pause-circle', { 'me-1': !compact }]" /><template v-if="!compact">{{ paused ? 'Resume' : 'Pause' }}</template>
  </button>
</template>
