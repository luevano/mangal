<script setup lang="ts">
import { computed } from 'vue'
import ProviderName from '@/components/ProviderName.vue'
import TimeText from '@/components/TimeText.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { chapterNumber, type Read } from './types'

// clearing read history (kind history-clear): the reads forgotten, by manga
const props = defineProps<{ detail: Read[] }>()
const mangas = computed(() => {
  const out = new Map<string, { title: string; provider: string; manga: number; reads: Read[] }>()
  for (const r of props.detail) {
    const k = `${r.Provider}/${r.MangaID}`
    if (!out.has(k)) out.set(k, { title: r.MangaTitle, provider: r.Provider, manga: r.LibraryManga, reads: [] })
    out.get(k)!.reads.push(r)
  }
  return [...out.values()]
})
</script>

<template>
  <PlanCounts :parts="[`${detail.length} chapters forgotten`, `${mangas.length} ${mangas.length === 1 ? 'manga' : 'mangas'}`]" />
  <PlanRows>
    <PlanRow v-for="m in mangas" :key="m.provider + m.title" :manga="m.manga || undefined" expandable :title="m.title">
      <template #badges><ProviderName :id="m.provider" /><span class="badge text-bg-light border">{{ m.reads.length }} chapters</span></template>
      <ul class="list-unstyled mb-0">
        <li v-for="r in m.reads" :key="r.Chapter">Chapter {{ chapterNumber(r.Chapter) }}<span v-if="r.ChapterTitle" class="text-secondary"> “{{ r.ChapterTitle }}”</span> · <TimeText :at="r.Last" /></li>
      </ul>
    </PlanRow>
  </PlanRows>
</template>
