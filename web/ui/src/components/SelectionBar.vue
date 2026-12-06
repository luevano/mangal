<script setup lang="ts">
// what to do with the ticked rows (chapters, notifications): mark them read or unread (when
// marks), what the page adds (the slot), and Unselect
withDefaults(defineProps<{ count: number; busy?: boolean; marks?: boolean }>(), { marks: true })
defineEmits<{ mark: [unread: boolean]; unselect: [] }>()
</script>

<template>
  <div class="d-flex flex-wrap align-items-center gap-2 mb-2" data-test="selection-bar">
    <span class="small">{{ count }} selected:</span>
    <template v-if="marks">
      <button class="btn btn-sm btn-outline-primary py-0" :disabled="busy" data-test="mark-selected-read" @click="$emit('mark', false)"><i class="bi bi-check2-circle me-1" />Mark read</button>
      <button class="btn btn-sm btn-outline-secondary py-0" :disabled="busy" data-test="mark-selected-unread" @click="$emit('mark', true)"><i class="bi bi-eye-slash me-1" />Mark unread</button>
    </template>
    <slot />
    <button class="btn btn-sm btn-link py-0" data-test="unselect" @click="$emit('unselect')">Unselect</button>
  </div>
</template>
