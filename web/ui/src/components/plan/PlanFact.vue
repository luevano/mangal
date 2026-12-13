<script setup lang="ts">
// a labelled line of a plan's detail: a muted label, then the value (the slot)
defineProps<{ label: string }>()
</script>

<template>
  <div class="d-flex flex-wrap gap-2 align-items-baseline mb-1" data-test="plan-fact">
    <span class="text-secondary plan-fact-label">{{ label }}</span>
    <span class="d-flex flex-wrap gap-1 align-items-center"><slot /></span>
  </div>
</template>

<style scoped>
.plan-fact-label {
  min-width: 6.5rem;
}
</style>
