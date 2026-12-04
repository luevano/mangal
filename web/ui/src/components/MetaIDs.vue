<script setup lang="ts">
import type { MetadataID } from '@/api/schemas'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
defineProps<{ ids: MetadataID[] }>()
</script>

<template>
  <span class="d-inline-flex flex-wrap gap-1">
    <MetaIDBadge v-for="id in ids" :key="id.source + id.id" :source="id.source" :id="id.id" />
  </span>
</template>
