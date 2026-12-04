<script setup lang="ts">
// what to do with the selected chapters: mark them read or unread, what the page adds
// (the slot), and unselect when the page has no other way
defineProps<{ count: number; busy?: boolean; unselect?: boolean }>()
defineEmits<{ mark: [unread: boolean]; unselect: [] }>()
</script>

<template>
  <div class="d-flex flex-wrap align-items-center gap-2 mb-2" data-test="selection-bar">
    <span class="small">{{ count }} selected:</span>
    <button class="btn btn-sm btn-outline-primary py-0" :disabled="busy" data-test="mark-selected-read" @click="$emit('mark', false)"><i class="bi bi-check2-circle me-1" />Mark read</button>
    <button class="btn btn-sm btn-outline-secondary py-0" :disabled="busy" data-test="mark-selected-unread" @click="$emit('mark', true)"><i class="bi bi-eye-slash me-1" />Mark unread</button>
    <slot />
    <button v-if="unselect" class="btn btn-sm btn-link py-0" @click="$emit('unselect')">Unselect</button>
  </div>
</template>
