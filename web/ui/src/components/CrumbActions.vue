<script setup lang="ts">
import { onMounted, ref } from 'vue'

// a page's own buttons, on the crumbs' row at its right (AppCrumbs); in place without the row
// (a test mounts the page alone)
const row = ref(false)
onMounted(() => (row.value = !!document.getElementById('crumb-actions')))
</script>

<template>
  <Teleport defer to="#crumb-actions" :disabled="!row"><slot /></Teleport>
</template>
