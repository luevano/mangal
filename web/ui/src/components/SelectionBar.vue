<script setup lang="ts">
import { onBeforeUnmount, onMounted, onUpdated, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
// what to do with the ticked rows (chapters, notifications): mark them read or unread (when
// marks), what the page adds (the slot), and Unselect. Pages put it right after their tabs or
// heading, in the row marked data-selection-row, their own buttons staying on the right. When
// the row can't hold its items and the selection on one line it's docked: a bar fixed at the
// window's bottom, so it never moves the list
withDefaults(defineProps<{ count: number; busy?: boolean; marks?: boolean }>(), { marks: true })
defineEmits<{ mark: [unread: boolean]; unselect: [] }>()

const el = ref<HTMLElement>()
const inner = ref<HTMLElement>()
// no row to fit in (or not laid out): docked
const docked = ref(true)
const px = (v: string) => parseFloat(v) || 0
function layout() {
  const row = el.value?.closest<HTMLElement>('[data-selection-row]')
  if (!row || !inner.value || !row.clientWidth) return void (docked.value = true)
  // the row's item holding the bar, the others as they are, the bar at its content's width
  const mine = [...row.children].find((c) => c.contains(el.value!)) as HTMLElement | undefined
  // the bar's natural width, its buttons on one line whether docked (wrapping) or not
  const items = [...inner.value.children] as HTMLElement[]
  const gap = px(getComputedStyle(inner.value).columnGap)
  let need = items.reduce((w, c) => w + c.offsetWidth, 0) + gap * (items.length - 1)
  const rs = getComputedStyle(row)
  need += px(rs.columnGap) * (row.children.length - 1)
  for (const c of row.children) {
    const cs = getComputedStyle(c)
    // a spacer's auto margin (ms-auto, me-auto) is the room left over, not needed room
    if (!c.classList.contains('ms-auto')) need += px(cs.marginLeft)
    if (!c.classList.contains('me-auto')) need += px(cs.marginRight)
    if (c !== mine) need += (c as HTMLElement).offsetWidth
  }
  docked.value = need > row.clientWidth - px(rs.paddingLeft) - px(rs.paddingRight)
  observe(row)
}
const observer = new ResizeObserver(() => layout())
function observe(row: HTMLElement) {
  observer.observe(row)
  for (const c of row.children) observer.observe(c)
  if (inner.value) observer.observe(inner.value)
}
onMounted(layout)
onUpdated(layout)
onBeforeUnmount(() => observer.disconnect())
</script>

<template>
  <div ref="el" class="selection-bar" :class="{ docked }" data-test="selection-bar">
    <div ref="inner" class="selection-items tool-row">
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
.selection-items {
  display: inline-flex;
}
.docked {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 1030;
  padding: 0.5rem 0.75rem;
  background: var(--bs-body-bg);
  border-top: 1px solid var(--bs-border-color);
  box-shadow: var(--mg-shadow-bar);
}
.docked .selection-items {
  flex-wrap: wrap;
}
</style>
