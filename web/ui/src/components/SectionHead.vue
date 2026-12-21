<script setup lang="ts">
// SectionHead is a section's heading inside a page, the same everywhere: its icon, the title
// small in capitals (as the cards' titles, GoToCard's), what goes with it on the right
defineProps<{ icon?: string; title: string }>()
</script>

<template>
  <h6 class="section-head">
    <i v-if="icon" class="bi" :class="icon" />
    <span class="section-title">{{ title }}</span>
    <span v-if="$slots.default" class="section-side"><slot /></span>
  </h6>
</template>

<style scoped>
.section-head {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  margin: 1.25rem 0 0.5rem;
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--bs-secondary-color);
}
.section-side {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-weight: normal;
  letter-spacing: normal;
  text-transform: none;
}
</style>
