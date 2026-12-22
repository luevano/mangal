<script setup lang="ts">
// which of the ticked chapters the dialog's action isn't for, and why (composables/leftOut)
defineProps<{ text?: string }>()
</script>

<template>
  <p v-if="text" class="small text-warning-emphasis mb-2" data-test="left-out">
    <i class="bi bi-exclamation-triangle me-1" />{{ text }}
  </p>
</template>
