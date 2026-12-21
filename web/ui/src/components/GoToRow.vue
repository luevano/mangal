<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { useGoTo } from '@/composables/goTo'
import { vClickNotSelect } from '@/composables/clickNotSelect'

// a table row that leads to another page, GoToCard's look for tables: the whole row is the
// link (hover or focus lights it up, a › shows in its last cell, a click or enter goes),
// its buttons keep their own clicks. The › takes a cell of its own: the table's header needs
// one more (empty) th. label names where it goes, for screen readers. Without to it's a
// plain row.
const props = defineProps<{ to?: RouteLocationRaw; label: string }>()
const go = useGoTo(() => props.to)
</script>

<template>
  <tr
    v-click-not-select
    :class="{ 'goto-on': !!to }"
    :role="to ? 'link' : undefined"
    :tabindex="to ? 0 : undefined"
    :aria-label="to ? label : undefined"
    @click="go"
    @keydown.enter="go"
  >
    <slot />
    <td class="goto-cell">
      <i v-if="to" class="bi bi-chevron-right goto-chevron" aria-hidden="true" />
    </td>
  </tr>
</template>

<style scoped>
.goto-on {
  cursor: pointer;
}
.goto-on:hover > :deep(td),
.goto-on:focus-visible > :deep(td) {
  --bs-table-bg-state: var(--mg-hover-bg);
}
.goto-on:focus-visible {
  outline: 2px solid var(--mg-focus);
  outline-offset: -2px;
}
.goto-cell {
  width: 1.25rem;
  padding-left: 0;
  text-align: right;
}
.goto-chevron {
  opacity: 0;
  color: var(--mg-accent);
  transition: opacity 0.15s;
}
.goto-on:hover .goto-chevron,
.goto-on:focus-visible .goto-chevron {
  opacity: 1;
}
</style>
