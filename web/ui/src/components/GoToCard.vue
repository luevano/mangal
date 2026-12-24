<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Comment, Fragment, useSlots, type VNode } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { useGoTo } from '@/composables/goTo'
import { vClickNotSelect } from '@/composables/clickNotSelect'

const { t } = useI18n()

// a block that leads to another page (ui-decisions.md, top rules): the whole block is the
// link, no "Page ›" link in it. On hover or focus it lights up and a › shows on the right;
// a click or enter goes. One line: the icon and title, then what it says on the right (side);
// a second line (the default slot) only for more. flat: a row inside a card (no frame).
// Without to it's the same block, not a link. A GoToCard inside one goes to its own page;
// buttons, links and menus inside keep their own clicks. The title slot replaces the title's
// text (badges, a toggle); title still names it for screen readers.
const props = defineProps<{ to?: RouteLocationRaw; title: string; icon?: string; flat?: boolean }>()
const slots = useSlots()
// a body only when the slot renders something (its v-ifs all false: none)
const shown = (vs: VNode[]): boolean =>
  vs.some((v) =>
    v.type === Fragment
      ? Array.isArray(v.children) && shown(v.children as VNode[])
      : v.type !== Comment
  )
const hasBody = () => !!slots.default && shown(slots.default())

const go = useGoTo(() => props.to)
</script>

<template>
  <section
    v-click-not-select
    :class="[flat ? 'goto-row' : 'card goto-card', { 'goto-on': !!to }]"
    :role="to ? 'link' : undefined"
    :tabindex="to ? 0 : undefined"
    :aria-label="to ? t('goto.its_page', { name: title }) : undefined"
    @click="go"
    @keydown.enter="go"
  >
    <div class="goto-head">
      <i v-if="icon" class="bi" :class="icon" />
      <span class="goto-title"
        ><slot name="title">{{ title }}</slot></span
      >
      <div class="goto-side"><slot name="side" /></div>
      <i v-if="to" class="bi bi-chevron-right goto-chevron" aria-hidden="true" />
    </div>
    <div v-if="hasBody()" class="goto-body"><slot /></div>
  </section>
</template>

<style scoped>
.goto-card {
  padding: 0.5rem 0.75rem;
}
.goto-row {
  padding: 0.1rem 0.25rem;
  border-radius: 0.25rem;
}
.goto-head {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  min-width: 0;
}
.goto-title {
  flex: 1 1 auto;
  min-width: 0;
}
.goto-card > .goto-head > .goto-title {
  white-space: nowrap;
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--bs-secondary-color);
}
.goto-card > .goto-head > .bi:first-child {
  color: var(--bs-secondary-color);
}
/* the side keeps its buttons on one line while it can: the title wraps first */
.goto-side {
  margin-left: auto;
  flex-shrink: 0;
  max-width: 75%;
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 0.25rem 0.5rem;
  font-size: 0.875rem;
}
/* phones: a side that doesn't fit beside the title goes under it */
@media (max-width: 575.98px) {
  .goto-head {
    flex-wrap: wrap;
  }
  .goto-side {
    max-width: 100%;
  }
}
.goto-body {
  font-size: 0.875rem;
  margin-top: 0.35rem;
}
/* the › keeps its room so nothing moves when it shows */
.goto-chevron {
  opacity: 0;
  color: var(--mg-accent);
  transition: opacity 0.15s;
}
.goto-on {
  cursor: pointer;
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.goto-on:hover,
.goto-on:focus-visible {
  background-color: var(--mg-hover-bg);
}
.goto-card.goto-on:hover,
.goto-card.goto-on:focus-visible {
  border-color: var(--mg-accent);
}
/* an inner one hovered: only it lights up */
.goto-card.goto-on:has(.goto-on:hover) {
  background-color: var(--bs-card-bg);
  border-color: var(--bs-border-color);
}
.goto-card.goto-on:has(.goto-on:hover) > .goto-head > .goto-chevron {
  opacity: 0;
}
.goto-on:focus-visible {
  outline: 2px solid var(--mg-focus);
  outline-offset: 1px;
}
.goto-on:hover > .goto-head > .goto-chevron,
.goto-on:focus-visible > .goto-head > .goto-chevron {
  opacity: 1;
}
</style>
