<script setup lang="ts">
// something to know before going on: an icon, then full sentences in the page's own color.
// warning (the default) or danger (it stops you)
withDefaults(defineProps<{ kind?: 'warning' | 'danger' }>(), { kind: 'warning' })
</script>

<template>
  <div class="note small" :class="`note-${kind}`" role="note">
    <i
      class="bi"
      :class="kind === 'danger' ? 'bi-x-octagon-fill' : 'bi-exclamation-triangle-fill'"
      aria-hidden="true"
    />
    <div class="min-w-0 flex-grow-1"><slot /></div>
  </div>
</template>

<style scoped>
.note {
  --note: var(--bs-warning);
  display: flex;
  gap: 0.5rem;
  padding: 0.35rem 0.6rem;
  margin: 0.35rem 0;
  border-left: 3px solid var(--note);
  border-radius: var(--bs-border-radius-sm);
  background: color-mix(in srgb, var(--note) 9%, transparent);
}
.note > .bi {
  color: var(--note);
}
.note-danger {
  --note: var(--bs-danger);
}
</style>
