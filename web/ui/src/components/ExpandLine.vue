<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

// one line that slides open to what's under it: its words and badges (head), a chevron turned
// while it's open. The whole line opens it, but its own links and buttons
const { t } = useI18n()
const open = ref(false)
function toggle(e: MouseEvent) {
  if (!(e.target as HTMLElement).closest('a, button')) open.value = !open.value
}
</script>

<template>
  <div class="expand-line">
    <div class="expand-head" data-test="expand" @click="toggle">
      <button
        type="button"
        class="expand-mark"
        :aria-expanded="open"
        :aria-label="t(open ? 'common.collapse' : 'common.expand')"
        @click="open = !open"
      >
        <i class="bi bi-chevron-right" />
      </button>
      <slot name="head" />
    </div>
    <div class="unfold" :class="{ folded: !open }" :inert="!open">
      <div class="unfold-clip">
        <div class="pt-2"><slot /></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.expand-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  cursor: pointer;
}
.expand-mark {
  border: 0;
  padding: 0;
  background: none;
  color: inherit;
  transition: rotate 0.25s;
}
.expand-mark[aria-expanded='true'] {
  rotate: 90deg;
}
.expand-head:hover .expand-mark {
  color: var(--mg-accent);
}
@media (prefers-reduced-motion: reduce) {
  .expand-mark {
    transition: none;
  }
}
/* folded, the clip's own room for focus rings would still show */
.folded > .unfold-clip {
  padding-bottom: 0;
}
</style>
