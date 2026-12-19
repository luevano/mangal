<script setup lang="ts">
// a chapter file's format and what its pages are, "CBZ (webp)": chapter and version rows alike
defineProps<{ format: string; pageFormat?: string }>()
</script>

<template>
  <span
    >{{ format
    }}<span v-if="pageFormat" class="text-secondary" data-test="page-format">
      ({{ pageFormat }})</span
    ></span
  >
</template>
