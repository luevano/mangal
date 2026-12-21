import { onBeforeUnmount, watch, type Ref } from 'vue'

// usePinned keeps a pinned (sticky) element's height in a CSS variable on the page, for the
// pinned ones below it to stick under it (top: var(--nav-h) ...); 0 once it's gone
export function usePinned(el: Ref<HTMLElement | null | undefined>, name: string) {
  const root = document.documentElement.style
  const observer = new ResizeObserver(() =>
    root.setProperty(name, `${el.value?.offsetHeight ?? 0}px`)
  )
  // an element that shows later (after a load) or changes is measured from then on
  watch(
    el,
    (now, before) => {
      if (before) observer.unobserve(before)
      if (now) observer.observe(now)
      else root.setProperty(name, '0px')
    },
    { immediate: true, flush: 'post' }
  )
  onBeforeUnmount(() => {
    observer.disconnect()
    root.setProperty(name, '0px')
  })
}
