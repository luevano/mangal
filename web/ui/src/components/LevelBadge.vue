<script setup lang="ts">
// a notification's level or a health finding's severity
defineProps<{ level: string }>()
const cls: Record<string, string> = {
  error: 'text-bg-danger',
  warning: 'text-bg-warning',
  info: 'text-bg-info',
  success: 'text-bg-success'
}
</script>

<template>
  <span class="badge" :class="cls[level] ?? 'text-bg-secondary'">{{ level }}</span>
</template>
