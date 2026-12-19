<script setup lang="ts">
import { computed } from 'vue'
import BeforeAfter from './BeforeAfter.vue'
import MemoryLine from './MemoryLine.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, chapterNumber, type RepackDetail } from './types'

type Chapter = RepackDetail['chapters'][number]

// a repack (kind repack): per chapter its steps as badges, pages and format before → after,
// whether the new version becomes the chapter's file, and where the one it has goes
const props = defineProps<{ detail: RepackDetail }>()
const todo = computed(() => props.detail.chapters.filter((c) => !c.nothing))
const pages = (list: number[]) => (list.length === 1 ? `page ${list[0]}` : `${list.length} pages`)
const steps = (c: Chapter) => {
  const out: string[] = []
  if (c.removed?.length) out.push(`removes ${pages(c.removed)}`)
  if (c.upscale && props.detail.upscale) out.push(`upscale ${props.detail.upscale.scale ?? 2}×`)
  if (c.spreads) out.push(`splits ${c.spreads} ${c.spreads === 1 ? 'spread' : 'spreads'} ${c.right_to_left ? 'right to left' : 'left to right'}${props.detail.split_mode === 'fold' ? ' at the fold' : ''}`)
  if (c.webp) out.push(`WebP ${props.detail.quality || 90}`)
  if (c.to !== c.format) out.push(`as ${c.to}`)
  return out
}
const original = computed(() => (props.detail.inactive ? '' : props.detail.keep_original ? 'kept in .versions/' : 'to the trash'))
</script>

<template>
  <PlanCounts
    :parts="[
      `${todo.length} ${todo.length === 1 ? 'chapter' : 'chapters'} repacked`,
      detail.chapters.length > todo.length && `${detail.chapters.length - todo.length} unchanged`,
      detail.inactive ? 'new versions kept aside, the chapters stay' : `originals ${original}`,
      detail.preview && 'a preview first: nothing is written until you keep it'
    ]"
  />
  <MemoryLine v-if="detail.memory" :memory="detail.memory" />
  <PlanRows>
    <PlanRow v-for="c in detail.chapters" :key="c.path" expandable :title="`Chapter ${chapterNumber(c.chapter)}`" data-test="repack-row">
      <template #badges>
        <span v-for="s in steps(c)" :key="s" class="badge text-bg-info" data-test="repack-step">{{ s }}</span>
        <span v-if="c.nothing" class="badge text-bg-light border">unchanged</span>
        <span v-else class="badge text-bg-light border">{{ c.pages }} → {{ c.pages_after }} pages</span>
        <span v-if="!c.nothing" class="badge" :class="detail.inactive ? 'text-bg-light border' : 'text-bg-success'">{{ detail.inactive ? 'inactive' : 'active' }}</span>
        <span v-if="c.no_pages && !c.nothing" class="badge text-bg-warning" data-test="repack-read-only">read only</span>
        <span v-if="c.stream" class="badge text-bg-warning" data-test="repack-streamed">streamed</span>
      </template>
      <div v-if="c.nothing" class="text-secondary">Nothing to do with these options.</div>
      <template v-else>
        <div><BeforeAfter files :from="base(c.path)" :to="c.target ? base(c.target) : undefined" none="kept in .versions/" /></div>
        <div class="text-secondary">
          {{ c.format }} <i class="bi bi-arrow-right" /> {{ c.to }}<template v-if="!detail.inactive"> · original {{ original }}</template>
        </div>
        <div v-if="c.direction_unknown" class="text-warning"><i class="bi bi-exclamation-triangle me-1" />The chapter doesn't say its reading direction: right to left.</div>
        <div v-if="c.no_pages" class="text-warning"><i class="bi bi-exclamation-triangle me-1" />A {{ c.to }} can only be read: it can't be repacked again or compared side by side.</div>
        <div v-if="c.no_comic_info" class="text-warning"><i class="bi bi-exclamation-triangle me-1" />A {{ c.to }} holds no ComicInfo.xml: the chapter's metadata isn't carried over.</div>
      </template>
    </PlanRow>
  </PlanRows>
  <div v-if="detail.keep_original && !detail.inactive && todo.length" class="small text-warning" data-test="repack-plan-disk"><i class="bi bi-exclamation-triangle me-1" />Keeping originals takes the disk space of both versions.</div>
  <div v-else-if="!detail.inactive && todo.length" class="small text-secondary">Undo or the trash bring the originals back.</div>
</template>
