<script setup lang="ts" generic="T">
import { nextTick } from 'vue'

// a row's box (useSelection): shift-click takes every row since the last one clicked, a long
// press does on a touch screen
const props = defineProps<{
  sel: { has: (row: T) => boolean; toggle: (row: T, range?: boolean) => void }
  row: T
}>()

// the click comes before its change, which doesn't know about shift
let shift = false
async function pick(e: Event, range: boolean) {
  shift = false
  const box = e.target as HTMLInputElement
  props.sel.toggle(props.row, range)
  // the browser flips the box itself; when the row's state didn't change nothing re-renders it
  await nextTick()
  box.checked = props.sel.has(props.row)
}
function press(e: MouseEvent) {
  if ((e as PointerEvent).pointerType !== 'touch') return
  e.preventDefault()
  void pick(e, true)
}
</script>

<template>
  <input
    class="form-check-input"
    type="checkbox"
    :checked="sel.has(row)"
    @mousedown.shift.prevent
    @click="shift = $event.shiftKey"
    @change="pick($event, shift)"
    @contextmenu="press"
  />
</template>
