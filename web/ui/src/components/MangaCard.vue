<script setup lang="ts">
import type { Manga } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import { vClickNotSelect } from '@/composables/clickNotSelect'

// a search result: its cover and title (the id in the tooltip); click it (or enter) to open
// or pick it. It lights up on hover as a GoToCard; goes: it opens the manga's page, so the ›
// shows too
const props = defineProps<{
  manga: Pick<Manga, 'id' | 'title' | 'cover' | 'url'>
  picked?: boolean
  goes?: boolean
}>()
</script>

<template>
  <div
    v-click-not-select
    class="card manga-card"
    :class="{ 'border-primary': picked }"
    :role="goes ? 'link' : 'button'"
    tabindex="0"
    :aria-label="goes ? `${manga.title}: go to its page` : `Pick ${manga.title}`"
    @keydown.enter="($event.currentTarget as HTMLElement).click()"
  >
    <CoverImg
      class="card-img-top"
      size="card"
      :src="manga.cover ? imageURL(manga.cover, manga.url) : undefined"
    />
    <div class="card-body p-2 d-flex gap-1">
      <div class="small fw-semibold clamp-2 me-auto" :title="`${manga.title} (${manga.id})`">
        {{ manga.title }}
      </div>
      <i v-if="props.goes" class="bi bi-chevron-right goto-chevron small" aria-hidden="true" />
    </div>
  </div>
</template>

<style scoped>
.manga-card {
  cursor: pointer;
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.manga-card:hover,
.manga-card:focus-visible {
  border-color: var(--mg-accent);
  background-color: var(--mg-hover-bg);
}
.manga-card:focus-visible {
  outline: 2px solid var(--mg-focus);
  outline-offset: 1px;
}
.goto-chevron {
  opacity: 0;
  color: var(--mg-accent);
  transition: opacity 0.15s;
}
.manga-card:hover .goto-chevron,
.manga-card:focus-visible .goto-chevron {
  opacity: 1;
}
</style>
