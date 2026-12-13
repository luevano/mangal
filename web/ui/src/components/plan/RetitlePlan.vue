<script setup lang="ts">
import { computed } from 'vue'
import ProviderName from '@/components/ProviderName.vue'
import BeforeAfter from './BeforeAfter.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, chapterNumber, type RetitleDetail } from './types'

// giving a manga's chapters another provider manga's titles (kind retitle): per chapter its
// title and file before → after, ComicInfo.xml too, why one is skipped; the chapters without one
const props = defineProps<{ detail: RetitleDetail }>()
const rows = computed(() => props.detail.plan.Retitles ?? [])
const todo = computed(() => rows.value.filter((r) => !r.Skip).length)
const unmatched = computed(() => [...new Set((props.detail.plan.Unmatched ?? []).map((d) => chapterNumber(d.Chapter)))])
</script>

<template>
  <PlanFact label="Titles from"><ProviderName :id="detail.provider.id" icon /> {{ detail.from.title }}</PlanFact>
  <PlanCounts :parts="[`${todo} ${todo === 1 ? 'chapter' : 'chapters'} retitled`, rows.length > todo && `${rows.length - todo} skipped`, unmatched.length && `${unmatched.length} without a title there`]" />
  <PlanRows v-if="rows.length">
    <PlanRow v-for="r in rows" :key="r.Download.Path" :title="`Chapter ${chapterNumber(r.Download.Chapter)}`" data-test="retitle-row">
      <template #badges>
        <span v-if="r.Skip" class="badge text-bg-warning">skipped</span>
        <span v-else-if="r.ComicInfo" class="badge text-bg-secondary">ComicInfo.xml</span>
      </template>
      <div><BeforeAfter :from="r.Download.ChapterTitle || undefined" :to="r.Title" /></div>
      <div v-if="r.To !== r.Download.Path"><BeforeAfter files :from="base(r.Download.Path)" :to="base(r.To)" /></div>
      <div v-if="r.Skip" class="text-warning"><i class="bi bi-exclamation-triangle me-1" />{{ r.Skip }}</div>
    </PlanRow>
  </PlanRows>
  <PlanFact v-if="unmatched.length" label="No title there" class="small" data-test="retitle-unmatched">
    <span v-for="n in unmatched" :key="n" class="badge text-bg-light border">{{ n }}</span>
  </PlanFact>
</template>
