<script setup lang="ts">
// a plan's facts (PlanFact) in two columns: the labels as wide as the longest, the values
</script>

<template>
  <div class="plan-facts small mb-2"><slot /></div>
</template>

<style scoped>
.plan-facts {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 0.125rem 0.75rem;
  align-items: baseline;
}
.plan-facts > :deep(.plan-fact) {
  display: contents !important;
}
.plan-facts > :deep(.plan-fact) > .plan-fact-label {
  min-width: 0;
}
</style>
