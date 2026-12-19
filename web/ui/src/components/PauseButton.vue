<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// pause / resume, the same look everywhere; compact is the icon alone (a table row's)
defineProps<{ paused: boolean; compact?: boolean; disabled?: boolean }>()
defineEmits<{ toggle: [] }>()
const { t } = useI18n()
</script>

<template>
  <button
    type="button"
    class="btn btn-sm"
    :class="compact ? 'btn-link py-0' : 'btn-outline-secondary'"
    :disabled="disabled"
    :title="t(paused ? 'jobs.actions.resume' : 'jobs.actions.pause')"
    data-test="pause"
    @click="$emit('toggle')"
  >
    <i
      class="bi"
      :class="[paused ? 'bi-play-circle' : 'bi-pause-circle', { 'me-1': !compact }]"
    /><template v-if="!compact">{{
      t(paused ? 'jobs.actions.resume' : 'jobs.actions.pause')
    }}</template>
  </button>
</template>
