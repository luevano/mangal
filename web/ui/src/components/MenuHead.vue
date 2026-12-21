<script setup lang="ts">
import CopyButton from '@/components/CopyButton.vue'

// a menu's first part, the same in every badge's menu: what it is (label, the slot's extras
// after it: a match's score), the value under it with a copy button, then a divider
defineProps<{ label?: string; value: string; copyLabel: string; labelTitle?: string }>()
</script>

<template>
  <div class="dropdown-header menu-head" data-test="menu-head">
    <div v-if="label || $slots.default" :title="labelTitle" data-test="menu-head-label">
      {{ label }}<slot />
    </div>
    <div class="d-flex align-items-start gap-2">
      <span class="user-select-all text-body text-break" data-test="menu-head-value">{{
        value
      }}</span>
      <CopyButton :text="value" :label="copyLabel" />
    </div>
  </div>
  <hr class="dropdown-divider" />
</template>

<style scoped>
/* a long value (a path) gets a wide menu, wrapping anywhere only past it */
.menu-head {
  white-space: normal;
  width: max-content;
  max-width: min(32rem, calc(100vw - 2rem));
}
.menu-head .text-break {
  overflow-wrap: anywhere;
}
</style>
