<script setup lang="ts">
// a short list as chips, one per item, instead of a joined sentence; none shows when it's empty
defineProps<{ items?: string[]; none?: string; muted?: boolean }>()
</script>

<template>
  <span v-if="items?.length" class="text-chips">
    <span
      v-for="(it, i) in items"
      :key="i"
      class="badge border fw-normal"
      :class="muted ? 'text-secondary bg-transparent' : 'text-bg-light'"
      >{{ it }}</span
    >
  </span>
  <span v-else-if="none" class="text-secondary">{{ none }}</span>
</template>

<style scoped>
.text-chips {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  vertical-align: middle;
}
</style>
