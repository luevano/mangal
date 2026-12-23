<script lang="ts">
import { shallowReactive } from 'vue'

// the open dialogs, the newest last: only that one shows, the ones under it wait as they
// were (Back returns to them) and escape closes only it
export type ModalSize = 'small' | 'medium' | 'large' | 'full'
const stack = shallowReactive<{ title: string }[]>([])
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import SiteText from '@/components/SiteText.vue'

// every dialog's frame: title and ×, the body (default slot), the buttons (footer slot);
// form makes the content a form (enter submits). It's drawn on the page itself, so where it's
// opened from never styles it. Sizes: small (a confirm, a login, a short form), medium (forms,
// searches, plans), large (wide tables, pages), full; as tall as its content, or the whole
// window (tall: the searches, their results take the room). Closing, one rule: the × and
// escape close every dialog (back to the one under it); a click outside only a dismissable one
// (nothing to lose); busy (applying) ignores all three
defineOptions({ inheritAttrs: false })
const props = withDefaults(
  defineProps<{
    title: string
    open: boolean
    size?: ModalSize
    tall?: boolean
    form?: boolean
    dismissable?: boolean
    busy?: boolean
  }>(),
  { size: 'small' }
)
const SIZES = { small: '', medium: 'modal-lg', large: 'modal-xl', full: 'modal-fullscreen' }
const emit = defineEmits<{ close: []; submit: [] }>()
const { t } = useI18n()

const me = shallowReactive({ title: props.title })
watch(
  () => props.title,
  (title) => (me.title = title)
)
const root = ref<HTMLElement>()
const place = computed(() => stack.indexOf(me))
const covered = computed(() => place.value >= 0 && place.value < stack.length - 1)
const under = computed(() => stack[place.value - 1])
// the focus inside, so the keys go to it (screen readers too)
function focus() {
  void nextTick(() => {
    if (root.value && !root.value.contains(document.activeElement)) root.value.focus()
  })
}
watch(covered, (c) => c || focus())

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
      stack.push(me)
      focus()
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
  <Teleport v-if="open" to="body">
    <template v-if="open">
      <div
        ref="root"
        class="modal d-block"
        :class="{ covered }"
        :style="{ zIndex: 1055 + Math.max(place, 0) }"
        :inert="covered"
        tabindex="-1"
        role="dialog"
        aria-modal="true"
        v-bind="$attrs"
        @mousedown="down"
        @click="outside"
      >
        <div
          class="modal-dialog modal-dialog-scrollable modal-dialog-centered"
          :class="[SIZES[size], { tall }]"
        >
          <component
            :is="form ? 'form' : 'div'"
            class="modal-content"
            @submit.prevent="emit('submit')"
          >
            <div class="modal-header">
              <div class="min-w-0">
                <button
                  v-if="under"
                  type="button"
                  class="btn btn-sm btn-outline-secondary py-0 mb-1 mw-100 text-truncate"
                  :disabled="busy"
                  data-test="modal-back"
                  @click="close"
                >
                  <i class="bi bi-chevron-left" />
                  {{
                    under.title === title
                      ? t('common.back')
                      : t('common.back_to', { title: under.title })
                  }}
                </button>
                <h5 class="modal-title text-break"><SiteText :text="title" /></h5>
              </div>
              <button
                type="button"
                class="btn-close"
                :aria-label="t('common.close')"
                :disabled="busy"
                @click="close"
              />
            </div>
            <div class="modal-body"><slot /></div>
            <div v-if="$slots.footer" class="modal-footer">
              <slot name="footer" :cancel="under ? t('common.back') : t('common.cancel')" />
            </div>
          </component>
        </div>
      </div>
      <div v-if="place <= 0" class="modal-backdrop show" data-test="modal-backdrop" />
    </template>
  </Teleport>
</template>

<style scoped>
/* kept as it was, scroll and all (visibility: a tick inside sets its own) */
.covered {
  opacity: 0;
}
.tall .modal-content {
  height: 100%;
}
</style>
