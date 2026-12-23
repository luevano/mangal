<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'

// a toggle (a button or a badge, its look from toggleClass) opening a menu of items
// (.dropdown-item links/buttons, .dropdown-header, .dropdown-divider): it closes on a
// pick, on escape and when the focus leaves it (the menu takes the focus itself, tabindex,
// so a click on its text doesn't close it and the text can be selected)
// caret: the ▾ after the toggle (off for icon toggles: the bell, a column's funnel);
// menuClass: the menu's own size; inert: no menu (the toggle stays); toggleLabel/toggleTest: the toggle's aria-label and data-test; `opened` when it opens (to load what it shows), `closed` however it closes, `toggled` on the toggle's own clicks
const props = withDefaults(
  defineProps<{
    toggleClass?: string
    label?: string
    align?: 'start' | 'end'
    title?: string
    caret?: boolean
    menuClass?: string
    toggleLabel?: string
    toggleTest?: string
    inert?: boolean
  }>(),
  {
    toggleClass: 'btn btn-sm btn-outline-secondary',
    label: undefined,
    align: 'start',
    title: undefined,
    caret: true,
    menuClass: undefined,
    toggleLabel: undefined,
    toggleTest: undefined,
    inert: false
  }
)
const emit = defineEmits<{ opened: []; closed: []; toggled: [open: boolean] }>()
const open = ref(false)
// inert: the toggle opens nothing (the bell while its page is open)
function toggle() {
  if (props.inert) return
  open.value = !open.value
  emit('toggled', open.value)
  if (open.value) emit('opened')
}
defineExpose({
  open: () => open.value || toggle(),
  close: () => (open.value = false)
})
watch(open, (v) => v || emit('closed'))

// the menu stays inside the window: shifted sideways when it would open past an edge (a
// toggle near the left with align end, a narrow window), also as it or the window resizes
const menu = useTemplateRef<HTMLElement>('menu')
const shift = ref(0)
const margin = 8
function fit() {
  const el = menu.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const vw = document.documentElement.clientWidth
  let d = 0
  if (r.right > vw - margin) d = vw - margin - r.right
  if (r.left + d < margin) d = margin - r.left
  if (d) shift.value += d
}
const resized = new ResizeObserver(fit)
watch(menu, (el, old) => {
  if (old) resized.unobserve(old)
  shift.value = 0
  if (el) {
    resized.observe(el)
    nextTick(fit)
  }
})
watch(open, (v) => (v ? addEventListener('resize', fit) : removeEventListener('resize', fit)))
onBeforeUnmount(() => {
  resized.disconnect()
  removeEventListener('resize', fit)
})

// escape closes the open menu only, not the dialog it's in
function escape(e: KeyboardEvent) {
  if (!open.value) return
  e.preventDefault()
  open.value = false
}
function blur(e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) open.value = false
}
// a pick closes it (the item's own click still runs)
function picked(e: MouseEvent) {
  if ((e.target as HTMLElement).closest('.dropdown-item')) open.value = false
}
</script>

<template>
  <div class="dropdown d-inline-flex" @focusout="blur" @keydown.esc="escape">
    <button
      type="button"
      :class="[toggleClass, { 'dropdown-toggle': props.caret }]"
      :title="title"
      :aria-label="toggleLabel"
      :aria-expanded="open"
      aria-haspopup="menu"
      :data-test="toggleTest"
      @click="toggle"
    >
      <slot name="toggle">{{ label }}</slot>
    </button>
    <div
      v-if="open"
      ref="menu"
      class="dropdown-menu show"
      :style="shift ? { translate: `${shift}px 0` } : undefined"
      :class="[align === 'end' ? 'dropdown-menu-end end-0' : 'start-0', menuClass]"
      role="menu"
      tabindex="-1"
      @click="picked"
    >
      <slot />
    </div>
  </div>
</template>

<style scoped>
.dropdown-menu {
  top: 100%;
  max-width: calc(100vw - 1rem);
  margin-top: 0.125rem;
  user-select: text;
}
.dropdown-menu:focus {
  outline: none;
}
</style>
