<script setup lang="ts">
import { computed } from 'vue'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import { useQueryRef } from '@/composables/useQueryRef'

// a settings-style page, Config's look: its parts listed on the left, one shown on the right
// (?p= keeps which, the first by default); a part with to is another page (a hover chevron).
// Each part's content is the slot named by its id. Phones: the list is a row of pills.
export type Pane = {
  id: string
  icon: string
  title: string
  side?: string | number
  to?: RouteLocationRaw
}
const props = defineProps<{ panes: Pane[]; label: string }>()
const router = useRouter()
const picked = useQueryRef('p')
const own = computed(() => props.panes.filter((p) => !p.to))
const current = computed(() => own.value.find((p) => p.id === picked.value) ?? own.value[0])
function pick(p: Pane) {
  if (p.to) void router.push(p.to)
  else picked.value = p.id === own.value[0]?.id ? '' : p.id
}
</script>

<template>
  <div class="panes-layout">
    <nav class="panes-side" :aria-label="label" data-test="panes">
      <button
        v-for="p in panes"
        :key="p.id"
        type="button"
        class="pane-item"
        :class="{ 'pane-on': p.id === current?.id, 'pane-goto': !!p.to }"
        :aria-current="p.id === current?.id ? 'page' : undefined"
        :data-test="`pane-${p.id}`"
        @click="pick(p)"
      >
        <i class="bi me-2" :class="p.icon" />
        <span class="text-truncate">{{ p.title }}</span>
        <span v-if="p.side !== undefined" class="pane-side">{{ p.side }}</span>
        <i v-if="p.to" class="bi bi-chevron-right goto-chevron" />
      </button>
    </nav>
    <main v-if="current" class="panes-main" :data-test="`pane-body-${current.id}`">
      <h5 class="panes-title"><i class="bi me-2" :class="current.icon" />{{ current.title }}</h5>
      <slot :name="current.id" />
    </main>
  </div>
</template>

<style scoped>
.panes-layout {
  display: grid;
  grid-template-columns: minmax(12rem, 16rem) minmax(0, 1fr);
  gap: 1.25rem;
  align-items: start;
}
.panes-side {
  position: sticky;
  top: calc(var(--nav-h, 0px) + 0.5rem);
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}
.pane-item {
  display: flex;
  align-items: center;
  min-width: 0;
  padding: 0.3rem 0.5rem;
  border: 0;
  border-radius: var(--bs-border-radius);
  background: none;
  color: var(--bs-body-color);
  text-align: start;
}
.pane-item:hover {
  background: var(--bs-tertiary-bg);
}
.pane-on,
.pane-on:hover {
  background: var(--bs-primary-bg-subtle);
  color: var(--bs-primary-text-emphasis);
  font-weight: 600;
}
.pane-goto {
  color: var(--bs-secondary-color);
}
.pane-side {
  margin-left: auto;
  padding-left: 0.5rem;
  font-size: 0.8em;
  color: var(--bs-secondary-color);
  font-weight: normal;
}
.goto-chevron {
  margin-left: auto;
  padding-left: 0.35rem;
  font-size: 0.8em;
  opacity: 0;
  transition: opacity 0.15s;
}
.pane-side + .goto-chevron {
  margin-left: 0;
}
.pane-item:hover .goto-chevron,
.pane-item:focus-visible .goto-chevron {
  opacity: 1;
}
.panes-title {
  display: flex;
  align-items: baseline;
  position: sticky;
  top: var(--nav-h, 0px);
  z-index: 5;
  margin-bottom: 0.75rem;
  padding: 0.5rem 0;
  background-color: var(--bs-body-bg);
}
@media (max-width: 767.98px) {
  .panes-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
  }
  .panes-side {
    position: static;
    flex-direction: row;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
  .pane-item {
    border: 1px solid var(--bs-border-color);
    border-radius: 50rem;
    padding: 0.15rem 0.65rem;
    font-size: 0.875rem;
  }
  .pane-on {
    border-color: transparent;
  }
  .goto-chevron {
    opacity: 1;
  }
}
@media (prefers-reduced-motion: reduce) {
  .goto-chevron {
    transition: none;
  }
}
</style>
