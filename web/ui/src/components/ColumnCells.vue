<script setup lang="ts">
import type { ColumnDef } from '@/composables/useColumns'

// a table row's cells in its columns' order (useColumns' shown), so every kind of row (a
// chapter, a version under it, a provider's chapter) lines up with the header and hides with
// it on narrow screens: a column's cell is the slot named by its id (none: an empty cell),
// with the column's class; cellClass adds the row's own per column
defineProps<{ cols: ColumnDef[]; cellClass?: Record<string, unknown> }>()
</script>

<template>
  <td v-for="c in cols" :key="c.id" :class="[c.class, cellClass?.[c.id]]" :data-col="c.id">
    <slot :name="c.id" />
  </td>
</template>
