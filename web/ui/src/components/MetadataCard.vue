<script setup lang="ts">
import type { MetadataResult } from '@/api/schemas'
import { imageURL } from '@/api/urls'
import { num } from '@/composables/format'
import CoverImg from '@/components/CoverImg.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'

// a metadata site's manga, the same everywhere (the picker's results, what's bound now, a
// replace's before and after): cover, title and year, format, status, chapters, authors and
// its id; badges adds next to the id, body under it, the default slot on the right (buttons)
defineProps<{ r: MetadataResult; source: string }>()
</script>

<template>
  <div class="d-flex gap-3 align-items-start">
    <CoverImg size="pick" :src="r.cover ? imageURL(r.cover) : undefined" />
    <div class="me-auto min-w-0">
      <div class="fw-semibold">{{ r.title }}<span v-if="r.year" class="text-secondary fw-normal"> ({{ r.year }})</span></div>
      <div class="small text-secondary dot-list">
        <span v-if="r.format">{{ r.format.toLowerCase() }}</span>
        <span v-if="r.status"><PublicationBadge :status="r.status" /></span>
        <span v-if="r.chapters">{{ num(r.chapters) }} chapters</span>
        <span v-if="r.authors?.length">{{ r.authors.slice(0, 2).join(', ') }}</span>
      </div>
      <div class="small">
        <MetaIDBadge :source="source" :id="r.id" :url="r.url" />
        <slot name="badges" />
      </div>
      <slot name="body" />
    </div>
    <slot />
  </div>
</template>
