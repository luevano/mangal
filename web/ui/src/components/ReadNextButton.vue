<script setup lang="ts">
import { num } from '@/composables/format'

// the next chapter to read: Start on the first one, Continue after
defineProps<{ chapter: number; title?: string; start: boolean }>()
defineEmits<{ click: [] }>()
</script>

<template>
  <button class="btn btn-sm btn-primary" data-test="read-next" title="The first chapter above the highest read" @click="$emit('click')">
    <i class="bi bi-book" /> {{ start ? 'Start' : 'Continue' }}: chapter {{ num(chapter) }}<span v-if="title" class="d-none d-lg-inline"> ({{ title }})</span>
  </button>
</template>
