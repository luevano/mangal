<script setup lang="ts">
// a part of a popup with several (Add to library, a manga's settings): boxed, its icon and
// name on top, its buttons (side) at the right of them
defineProps<{ icon: string; title: string }>()
</script>

<template>
  <section class="form-section">
    <h6 class="form-section-head">
      <i class="bi" :class="icon" /><span>{{ title }}</span>
      <span v-if="$slots.side" class="form-section-side"><slot name="side" /></span>
    </h6>
    <slot />
  </section>
</template>

<style scoped>
.form-section {
  border: 1px solid var(--bs-border-color);
  border-radius: var(--bs-border-radius);
  padding: 0.5rem 0.75rem;
  margin-bottom: 0.75rem;
}
.form-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  font-size: 0.875rem;
  font-weight: 600;
  margin-bottom: 0.5rem;
}
.form-section-side {
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem;
  margin-left: auto;
}
</style>
