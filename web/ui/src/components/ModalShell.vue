<script lang="ts">
// the open dialogs, the newest last: escape closes only the top one
const stack: symbol[] = []
</script>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

// every dialog's frame: title and ×, the body (default slot), the buttons (footer slot);
// form makes the content a form (enter submits). Closing, one rule (ui-decisions.md): the ×
// and escape close every dialog; a click outside only a dismissable one (nothing to lose:
// information, a result); busy (applying) ignores all three
defineOptions({ inheritAttrs: false })
const props = defineProps<{
  title: string
  open: boolean
  size?: 'sm' | 'lg' | 'xl'
  dialogClass?: string
  form?: boolean
  dismissable?: boolean
  busy?: boolean
}>()
const emit = defineEmits<{ close: []; submit: [] }>()
const { t } = useI18n()

const me = Symbol()
const root = ref<HTMLElement>()
// how many dialogs are under this one: each stacks over the last with its own backdrop
// between them (the lower one dimmed) and a stronger shadow
const depth = ref(0)

function close() {
  if (!props.busy) emit('close')
}
function onKey(e: KeyboardEvent) {
  if (e.key !== 'Escape' || e.defaultPrevented || stack[stack.length - 1] !== me) return
  e.preventDefault()
  close()
}
// a click outside: pressed and released on the backdrop (a drag out of a text box isn't one)
let downOutside = false
function down(e: MouseEvent) {
  downOutside = e.target === e.currentTarget
}
function outside(e: MouseEvent) {
  if (e.target === e.currentTarget && downOutside && props.dismissable) close()
}

watch(
  () => props.open,
  (o) => {
    const i = stack.indexOf(me)
    if (o && i < 0) {
      depth.value = stack.length
      stack.push(me)
      // the focus inside, so the keys go to it (screen readers too)
      void nextTick(() => {
        if (root.value && !root.value.contains(document.activeElement)) root.value.focus()
      })
    } else if (!o && i >= 0) stack.splice(i, 1)
  },
  { immediate: true }
)
onMounted(() => document.addEventListener('keydown', onKey))
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKey)
  const i = stack.indexOf(me)
  if (i >= 0) stack.splice(i, 1)
})
</script>

<template>
  <template v-if="open">
    <div
      ref="root"
      class="modal d-block"
      :class="{ stacked: depth > 0 }"
      :style="depth ? { zIndex: 1055 + depth * 10 } : undefined"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      v-bind="$attrs"
      @mousedown="down"
      @click="outside"
    >
      <div
        class="modal-dialog modal-dialog-scrollable"
        :class="[size ? `modal-${size}` : '', dialogClass]"
      >
        <component
          :is="form ? 'form' : 'div'"
          class="modal-content"
          @submit.prevent="emit('submit')"
        >
          <div class="modal-header">
            <h5 class="modal-title">{{ title }}</h5>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              :disabled="busy"
              @click="close"
            />
          </div>
          <div class="modal-body"><slot /></div>
          <div v-if="$slots.footer" class="modal-footer"><slot name="footer" /></div>
        </component>
      </div>
    </div>
    <div
      class="modal-backdrop show"
      :style="depth ? { zIndex: 1050 + depth * 10 } : undefined"
      data-test="modal-backdrop"
    />
  </template>
</template>

<style scoped>
.stacked .modal-content {
  box-shadow: 0 0.75rem 3rem rgba(0, 0, 0, 0.6);
}
</style>
