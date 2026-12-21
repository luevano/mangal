<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'

// a library manga as a small chip that goes to its page (in plans and dialogs), the ›
// after it; navigate comes first, for the dialog to close. With a slug (or nothing but the
// id) it's the manga's reference, never a bare id: the book icon and id/slug, its title on
// hover (MangaRef, from the API's refs: <MangaChip v-bind="ref" />); with only a title, the
// library icon and the title.
const { t } = useI18n()
const props = defineProps<{ id: number; title?: string; slug?: string }>()
const emit = defineEmits<{ navigate: [] }>()
const router = useRouter()
const isRef = computed(() => props.slug !== undefined || props.title === undefined)
const label = computed(() =>
  isRef.value ? (props.slug ? `${props.id}/${props.slug}` : `#${props.id}`) : props.title
)
function go() {
  emit('navigate')
  void router.push({
    name: 'library-manga',
    params: { id: props.id, slug: props.slug || undefined }
  })
}
</script>

<template>
  <button
    type="button"
    class="manga-chip"
    :title="title ?? t('goto.library_manga', { id })"
    :aria-label="t('goto.its_page', { name: title ?? t('goto.library_manga', { id }) })"
    :data-test="isRef ? 'manga-ref' : 'manga-chip'"
    @click="go"
  >
    <i class="bi" :class="isRef ? 'bi-book' : 'bi-collection'" aria-hidden="true" />
    <span class="text-truncate">{{ label }}</span>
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
  border-radius: var(--mg-radius);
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
  border-color: var(--mg-accent);
  background-color: var(--mg-hover-bg);
}
.manga-chip:focus-visible {
  outline: 2px solid var(--mg-focus);
  outline-offset: 1px;
}
.goto-chevron {
  color: var(--mg-accent);
  opacity: 0.5;
  transition: opacity 0.15s;
}
.manga-chip:hover .goto-chevron,
.manga-chip:focus-visible .goto-chevron {
  opacity: 1;
}
</style>
