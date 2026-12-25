<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
// what to do with the ticked rows (chapters, covers, notifications): mark them read or unread
// (when marks), what the page adds (the slot), and Unselect. Always a bar at the window's bottom:
// one place (over the job bar when there's one), and it never moves the list
withDefaults(defineProps<{ count: number; busy?: boolean; marks?: boolean }>(), { marks: true })
defineEmits<{ mark: [unread: boolean]; unselect: [] }>()
</script>

<template>
  <Transition name="selection-bar" appear>
    <div v-if="count" class="selection-bar" data-test="selection-bar">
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
  </Transition>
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
  transition:
    transform var(--bar-slide),
    bottom var(--bar-slide);
}
/* on top of the job bar, moving with it */
:global(body:has(.jobbar:not(.jobbar-leave-active)) .selection-bar) {
  bottom: var(--jobbar-h);
}
.selection-bar-enter-from,
.selection-bar-leave-to {
  transform: translateY(100%);
}
</style>
