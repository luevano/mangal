import type { Directive } from 'vue'

// what inside a clickable block keeps its own click (and enter): buttons, links, form fields,
// menus and dialogs (they aren't teleported out)
export const own =
  'a, button, input, select, textarea, label, [role=button], [role=link], [role=menuitem], .dropdown-menu, .modal'

// selecting is whether text in el is selected: a click there ends a drag to copy it
export function selecting(el: Element): boolean {
  const s = window.getSelection()
  return !!s && !s.isCollapsed && s.getRangeAt(0).intersectsNode(el)
}

// a click that ends a selection in the block isn't one: dropped before the block's own click
// handlers (a capture listener, so it works for @click passed in too). Its buttons and links
// keep theirs; enter (a click without a pointer, detail 0) always goes.
function drop(e: MouseEvent) {
  const block = e.currentTarget as Element
  if (e.detail === 0 || !selecting(block)) return
  const inner = (e.target as Element).closest?.(own)
  if (inner && inner !== block && block.contains(inner)) return
  e.stopImmediatePropagation()
}

// vClickNotSelect goes on every block or row clickable as a whole (ui-decisions.md, "Selecting
// isn't clicking")
export const vClickNotSelect: Directive<HTMLElement> = {
  mounted: (el) => el.addEventListener('click', drop, true),
  unmounted: (el) => el.removeEventListener('click', drop, true)
}
