<script setup lang="ts">
import type { Manga } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'

// a search result: its cover and title (the id in the tooltip); click it to open or pick it
defineProps<{ manga: Pick<Manga, 'id' | 'title' | 'cover' | 'url'>; picked?: boolean }>()
</script>

<template>
  <div class="card clickable" :class="{ 'border-primary': picked }">
    <CoverImg class="card-img-top" size="card" :src="manga.cover ? imageURL(manga.cover, manga.url) : undefined" />
    <div class="card-body p-2">
      <div class="small fw-semibold clamp-2" :title="`${manga.title} (${manga.id})`">{{ manga.title }}</div>
    </div>
  </div>
</template>
