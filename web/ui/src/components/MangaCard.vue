<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import type { Manga } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import { useI18n } from 'vue-i18n'
import CoverImg from '@/components/CoverImg.vue'
import { vClickNotSelect } from '@/composables/clickNotSelect'

// a search result: its cover and title (the id in the tooltip); click it (or enter) to open
// or pick it. It lights up on hover as a GoToCard; goes: it opens the manga's page, so the ›
// shows too
const props = defineProps<{
  manga: Pick<Manga, 'id' | 'title' | 'cover' | 'url'>
  picked?: boolean
  // the manga's page, opened in a new tab by its own button (a card that's picked)
  page?: RouteLocationRaw
  goes?: boolean
  // the one the manga has now; off: it can't be picked
  current?: boolean
  off?: boolean
  // its site has more covers of it: a button shows them; coversOpen: they show
  covers?: boolean
  coversOpen?: boolean
}>()
const emit = defineEmits<{ covers: [] }>()
const { t } = useI18n()
</script>

<template>
  <div
    v-click-not-select
    class="card manga-card"
    :class="{ 'manga-picked': picked, 'manga-off': off }"
    :aria-disabled="off"
    :aria-pressed="goes ? undefined : !!picked"
    :role="goes ? 'link' : 'button'"
    tabindex="0"
    :aria-label="
      goes ? t('search.go_to', { title: manga.title }) : t('search.pick', { title: manga.title })
    "
    @keydown.enter="($event.currentTarget as HTMLElement).click()"
  >
    <span
      v-if="current"
      class="badge text-bg-info position-absolute top-0 start-0 m-1"
      data-test="card-current"
      >{{ t('provider_manga.field.current') }}</span
    >
    <RouterLink
      v-if="page"
      class="btn btn-sm btn-dark manga-page position-absolute top-0 end-0 m-1 py-0 px-1"
      :to="page"
      target="_blank"
      :title="t('search.open_page', { title: manga.title })"
      :aria-label="t('search.open_page', { title: manga.title })"
      data-test="card-page"
      @click.stop
      @keydown.enter.stop
      ><i class="bi bi-box-arrow-up-right"
    /></RouterLink>
    <button
      v-if="covers"
      type="button"
      class="btn btn-sm manga-page position-absolute top-0 start-0 m-1 py-0 px-1"
      :class="coversOpen ? 'btn-primary' : 'btn-dark'"
      :aria-expanded="coversOpen"
      :title="t('covers.add.volumes_tip', { title: manga.title })"
      data-test="card-covers"
      @click.stop="emit('covers')"
      @keydown.enter.stop
    >
      <i class="bi bi-images me-1" />{{ t('covers.add.volumes') }}
    </button>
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
.manga-picked {
  border-color: var(--mg-picked-edge);
  background-color: var(--mg-picked-bg);
}
.manga-off {
  opacity: 0.5;
  pointer-events: none;
}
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
