<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
// what to do with the ticked rows (chapters, notifications): mark them read or unread (when
// marks), what the page adds (the slot), and Unselect. Pages put it in place of the controls
// beside their tabs or heading; below 1200px it's a bar fixed at the window's bottom, so it
// never moves the list
withDefaults(defineProps<{ count: number; busy?: boolean; marks?: boolean }>(), { marks: true })
defineEmits<{ mark: [unread: boolean]; unselect: [] }>()
</script>

<template>
  <div class="selection-bar d-flex flex-wrap align-items-center gap-2" data-test="selection-bar">
    <span class="small">{{ t('selection.count', { count }) }}</span>
    <template v-if="marks">
      <button
        class="btn btn-sm btn-outline-primary py-0"
        :disabled="busy"
        data-test="mark-selected-read"
        @click="$emit('mark', false)"
      >
        <i class="bi bi-check2-circle me-1" />{{ t('selection.mark_read') }}
      </button>
      <button
        class="btn btn-sm btn-outline-secondary py-0"
        :disabled="busy"
        data-test="mark-selected-unread"
        @click="$emit('mark', true)"
      >
        <i class="bi bi-eye-slash me-1" />{{ t('selection.mark_unread') }}
      </button>
    </template>
    <slot />
    <button class="btn btn-sm btn-link py-0" data-test="unselect" @click="$emit('unselect')">
      {{ t('selection.unselect') }}
    </button>
  </div>
</template>

<style scoped>
@media (max-width: 1199.98px) {
  .selection-bar {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 1030;
    padding: 0.5rem 0.75rem;
    background: var(--bs-body-bg);
    border-top: 1px solid var(--bs-border-color);
    box-shadow: 0 -0.25rem 0.75rem rgba(0, 0, 0, 0.15);
  }
}
</style>
