<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
// what to do with the ticked rows (chapters, covers, notifications): mark them read or unread
// (when marks), what the page adds (the slot), and Unselect. Always a bar at the window's bottom:
// one place, and it never moves the list
withDefaults(defineProps<{ count: number; busy?: boolean; marks?: boolean }>(), { marks: true })
defineEmits<{ mark: [unread: boolean]; unselect: [] }>()
</script>

<template>
  <div class="selection-bar" data-test="selection-bar">
    <div class="tool-row flex-wrap">
      <span class="small">{{ t('selection.count', { count }) }}</span>
      <template v-if="marks">
        <button
          class="btn btn-sm btn-outline-primary"
          :disabled="busy"
          data-test="mark-selected-read"
          @click="$emit('mark', false)"
        >
          <i class="bi bi-check2-circle me-1" />{{ t('selection.mark_read') }}
        </button>
        <button
          class="btn btn-sm btn-outline-secondary"
          :disabled="busy"
          data-test="mark-selected-unread"
          @click="$emit('mark', true)"
        >
          <i class="bi bi-eye-slash me-1" />{{ t('selection.mark_unread') }}
        </button>
      </template>
      <slot />
      <button
        class="btn btn-sm btn-outline-secondary"
        data-test="unselect"
        @click="$emit('unselect')"
      >
        {{ t('selection.unselect') }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.selection-bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 1030;
  padding: 0.5rem 0.75rem;
  background: var(--bs-body-bg);
  border-top: 1px solid var(--bs-border-color);
  box-shadow: var(--mg-shadow-bar);
  animation: fade 0.15s ease-out;
}
@keyframes fade {
  from {
    opacity: 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  .selection-bar {
    animation: none;
  }
}
</style>
