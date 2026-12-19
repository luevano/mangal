<script setup lang="ts">
// the explanation of a control as a tooltip: a small grey info icon next to it, for a hint
// too long to sit under it
defineProps<{ text: string }>()
</script>

<template>
  <i
    class="bi bi-info-circle text-secondary small ms-1"
    :title="text"
    :aria-label="text"
    role="img"
    data-test="info-tip"
  />
</template>
