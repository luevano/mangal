<script setup lang="ts">
import { ref } from 'vue'

// a toggle (a button or a badge, its look from toggleClass) opening a menu of items
// (.dropdown-item links/buttons, .dropdown-header, .dropdown-divider): it closes on a
// pick, on escape and when the focus leaves it (the menu takes the focus itself, tabindex,
// so a click on its text doesn't close it and the text can be selected)
withDefaults(defineProps<{ toggleClass?: string; label?: string; align?: 'start' | 'end'; title?: string }>(), {
  toggleClass: 'btn btn-sm btn-outline-secondary',
  label: undefined,
  align: 'start',
  title: undefined
})
const open = ref(false)

function blur(e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) open.value = false
}
// a pick closes it (the item's own click still runs)
function picked(e: MouseEvent) {
  if ((e.target as HTMLElement).closest('.dropdown-item')) open.value = false
}
</script>

<template>
  <div class="dropdown d-inline-flex" @focusout="blur" @keydown.esc="open = false">
    <button type="button" :class="[toggleClass, 'dropdown-toggle']" :title="title" :aria-expanded="open" aria-haspopup="menu" @click="open = !open">
      <slot name="toggle">{{ label }}</slot>
    </button>
    <div v-if="open" class="dropdown-menu show" :class="align === 'end' ? 'dropdown-menu-end end-0' : 'start-0'" role="menu" tabindex="-1" @click="picked">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.dropdown-menu {
  top: 100%;
  margin-top: 0.125rem;
  user-select: text;
}
.dropdown-menu:focus {
  outline: none;
}
</style>
