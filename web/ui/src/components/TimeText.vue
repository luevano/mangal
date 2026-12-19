<script setup lang="ts">
import { computed } from 'vue'
import { ago, date } from '@/composables/format'

// a time, the same everywhere: how long ago (or until) with the date as tooltip, or the
// date with the ago as tooltip; `none` when there's none
const props = withDefaults(
  defineProps<{ at?: string | null; mode?: 'ago' | 'date'; none?: string }>(),
  { mode: 'ago', none: '' }
)
const shown = computed(() =>
  props.mode === 'ago' ? ago(props.at ?? undefined) : date(props.at ?? undefined)
)
const tip = computed(() =>
  props.mode === 'ago' ? date(props.at ?? undefined) : ago(props.at ?? undefined)
)
</script>

<template>
  <time v-if="shown" :datetime="at ?? undefined" :title="tip">{{ shown }}</time>
  <span v-else-if="none" class="text-secondary">{{ none }}</span>
</template>
