<script setup lang="ts">
import { coverFileURL, coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import FileChip from '@/components/FileChip.vue'
import type { CoverDetail } from './types'

// a cover switch (kind cover): the two covers side by side, current → new, and where each file goes
defineProps<{ detail: CoverDetail }>()
const source = (s: string) => (s === 'custom' ? 'uploaded' : s === 'file' ? 'found in the folder' : s)
</script>

<template>
  <div class="d-flex flex-wrap align-items-center gap-3 small" data-test="cover-plan">
    <figure v-if="detail.old" class="m-0 text-center" data-test="cover-plan-old">
      <CoverImg size="card" :src="detail.old.id ? coverFileURL(detail.manga, detail.old.id) : coverURL(detail.manga)" />
      <figcaption class="mt-1">
        <div class="text-secondary">Now · {{ source(detail.old.source) }}</div>
        <div><FileChip :path="detail.old_file!" /> <i class="bi bi-arrow-right text-secondary" /> <FileChip :path="`.covers/${detail.old.file}`" /></div>
      </figcaption>
    </figure>
    <i v-if="detail.old" class="bi bi-arrow-right fs-3 text-secondary" />
    <figure class="m-0 text-center" data-test="cover-plan-new">
      <CoverImg size="card" :src="coverFileURL(detail.manga, detail.cover.id)" />
      <figcaption class="mt-1">
        <div class="text-secondary">New · {{ source(detail.cover.source) }}</div>
        <div><FileChip :path="`.covers/${detail.cover.file}`" /> <i class="bi bi-arrow-right text-secondary" /> <FileChip :path="detail.file" /></div>
      </figcaption>
    </figure>
  </div>
  <p class="small text-secondary mt-2 mb-0">The files move, nothing is copied or trashed.</p>
</template>
