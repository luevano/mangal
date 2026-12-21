<script setup lang="ts">
// FoldedActions is a label (not a button) with its actions folded behind it: at rest two card
// edges peek out on its right in the actions' colour, so it's clear there's more under it;
// hovered or focused, the actions unfold beside it. The label slot's root gets the edges.
withDefaults(
  defineProps<{
    // the peeking edges' colour, the actions' own (a Bootstrap colour name)
    tone?: string
  }>(),
  { tone: 'primary' }
)
</script>

<template>
  <div
    class="folded d-inline-flex align-items-center"
    :style="{ '--folded-tone': `var(--bs-${tone})` }"
  >
    <span class="folded-label"><slot name="label" /></span>
    <span class="folded-actions" data-test="folded-actions"><slot /></span>
  </div>
</template>

<style scoped>
/* folded: no width, no opacity, room on the right for the edges; unfolded on hover or focus */
.folded {
  margin-right: 0.5rem;
  transition: margin-right 0.25s ease;
}
.folded:hover,
.folded:focus-within {
  margin-right: 0;
}
.folded-actions {
  display: inline-flex;
  gap: 0.25rem;
  max-width: 0;
  opacity: 0;
  overflow: hidden;
  white-space: nowrap;
  transition:
    max-width 0.25s ease,
    opacity 0.2s ease;
}
.folded:hover .folded-actions,
.folded:focus-within .folded-actions {
  max-width: 40rem;
  opacity: 1;
  margin-left: 0.25rem;
}
.folded-label {
  display: inline-flex;
}
.folded-label > :slotted(*) {
  box-shadow:
    3px 0 0 -1px var(--bs-body-bg),
    4px 0 0 -1px var(--folded-tone),
    7px 0 0 -2px var(--bs-body-bg),
    8px 0 0 -2px color-mix(in srgb, var(--folded-tone) 55%, transparent);
  transition: box-shadow 0.2s ease;
}
.folded:hover .folded-label > :slotted(*),
.folded:focus-within .folded-label > :slotted(*) {
  box-shadow: none;
}
@media (prefers-reduced-motion: reduce) {
  .folded,
  .folded-actions,
  .folded-label > :slotted(*) {
    transition: none;
  }
}
</style>
