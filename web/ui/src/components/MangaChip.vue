<script setup lang="ts">
import { useRouter } from 'vue-router'

// a library manga as a small chip that goes to its page (in plans and dialogs): the library
// icon, its title (or its id) and the ›. navigate comes first, for the dialog to close.
const props = defineProps<{ id: number; title?: string }>()
const emit = defineEmits<{ navigate: [] }>()
const router = useRouter()
function go() {
  emit('navigate')
  void router.push({ name: 'library-manga', params: { id: props.id } })
}
</script>

<template>
  <button type="button" class="manga-chip" :title="`Library manga ${id}`" :aria-label="`${title ?? `Library manga ${id}`}: go to its page`" data-test="manga-chip" @click="go">
    <i class="bi bi-collection" aria-hidden="true" />
    <span>{{ title ?? `library manga ${id}` }}</span>
    <i class="bi bi-chevron-right goto-chevron" aria-hidden="true" />
  </button>
</template>

<style scoped>
.manga-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  max-width: 100%;
  padding: 0 0.4rem;
  font-size: inherit;
  color: var(--bs-body-color);
  background-color: var(--bs-secondary-bg);
  border: 1px solid var(--bs-border-color);
  border-radius: 0.375rem;
  vertical-align: baseline;
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.manga-chip > .bi:first-child {
  color: var(--bs-secondary-color);
}
.manga-chip:hover,
.manga-chip:focus-visible {
  border-color: var(--accent);
  background-color: var(--bs-tertiary-bg);
}
.manga-chip:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.goto-chevron {
  color: var(--accent);
  opacity: 0.5;
  transition: opacity 0.15s;
}
.manga-chip:hover .goto-chevron,
.manga-chip:focus-visible .goto-chevron {
  opacity: 1;
}
</style>
