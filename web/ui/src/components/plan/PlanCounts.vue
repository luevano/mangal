<script setup lang="ts">
import { computed } from 'vue'

// a plan's summary bar: its counts, " · " between them (the empty ones left out)
const props = defineProps<{ parts: (string | number | false | null | undefined)[] }>()
const text = computed(() => props.parts.filter(Boolean).join(' · '))
</script>

<template>
  <div v-if="text" class="small text-secondary mb-2" data-test="plan-counts">{{ text }}</div>
</template>
