<script setup lang="ts">
import { ref } from 'vue'

// a settings-style page (Config, Accounts): a side column (its top fixed, the list under it
// scrolling on its own) and the main column, whose head (an intro, the shown part's title) is
// pinned under the tabs over what it heads. Both pinned only from 768px: on a phone it's one
// column, the side first
defineProps<{ label: string; sideClass?: Record<string, boolean>; sideTest?: string }>()
const main = ref<HTMLElement>()
// the main column back to its top when it's scrolled past it (a new part picked), else nothing
function toTop() {
  const el = main.value
  if (!el) return
  const nav =
    parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--nav-h')) || 0
  const phone = window.matchMedia?.('(max-width: 767.98px)').matches
  const top = el.getBoundingClientRect().top - nav
  if (phone || top < 0) window.scrollTo({ top: window.scrollY + top })
}
defineExpose({ toTop })
</script>

<template>
  <div class="pane-layout">
    <nav class="pane-side" :class="sideClass" :aria-label="label" :data-test="sideTest">
      <slot name="side-top" />
      <div class="pane-side-list"><slot name="side" /></div>
    </nav>
    <main ref="main" class="pane-main">
      <div class="pane-head"><slot name="head" /></div>
      <slot />
    </main>
  </div>
</template>

<style scoped>
.pane-layout {
  display: grid;
  grid-template-columns: minmax(13rem, 17rem) minmax(0, 1fr);
  gap: 1.25rem;
  align-items: start;
}
.pane-side {
  position: sticky;
  top: calc(var(--nav-h, 0px) + 0.5rem);
  max-height: calc(100vh - var(--nav-h, 0px) - 1rem);
  display: flex;
  flex-direction: column;
}
.pane-side-list {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: thin;
  padding-right: 0.25rem;
}
/* the page's top padding is under the tabs too: the head covers it when stuck */
.pane-head {
  position: sticky;
  top: var(--nav-h, 0px);
  z-index: 5;
  margin-top: -0.5rem;
  padding-top: 0.5rem;
  background-color: var(--bs-body-bg);
}
@media (max-width: 767.98px) {
  .pane-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
  }
  .pane-side {
    position: static;
    max-height: none;
  }
  .pane-head {
    position: static;
    margin-top: 0;
    padding-top: 0;
  }
}
</style>
