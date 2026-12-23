<script setup lang="ts">
// one line that opens to what's under it (details): its words and badges (head), a chevron
// turned while it's open
</script>

<template>
  <details class="expand-line">
    <summary>
      <i class="bi bi-chevron-right expand-mark" aria-hidden="true" /><slot name="head" />
    </summary>
    <div class="mt-2"><slot /></div>
  </details>
</template>

<style scoped>
summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  list-style: none;
  cursor: pointer;
}
summary::-webkit-details-marker {
  display: none;
}
summary:hover .expand-mark {
  color: var(--mg-accent);
}
.expand-mark {
  transition: rotate 0.15s;
}
.expand-line[open] > summary .expand-mark {
  rotate: 90deg;
}
</style>
