<script setup lang="ts">
import { date } from '@/composables/format'

// a chapter's read cell: ✓ (and how many times past one), when last in the tooltip
defineProps<{ reads?: number; last?: string }>()
</script>

<template>
  <span v-if="reads" class="text-success text-nowrap" :title="`read ${reads}×${last ? `, last ${date(last)}` : ''}`"><i class="bi bi-check2" />{{ reads > 1 ? reads : '' }}</span>
</template>
