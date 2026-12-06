<script setup lang="ts">
import { jobStateClass } from '@/composables/jobKinds'

// a job's status or a job kind's state, one colour per word everywhere
defineProps<{ status: string }>()
</script>

<template>
  <span class="badge" :class="jobStateClass[status] ?? 'text-bg-secondary'">{{ status }}</span>
</template>
