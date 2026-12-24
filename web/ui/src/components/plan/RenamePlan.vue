<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import NameTemplate from '@/components/NameTemplate.vue'
import RenameFolders from '@/components/RenameFolders.vue'
import { usePlan } from '@/stores/plan'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import type { RenamePlan } from './types'

const { t } = useI18n()

// a rename (kind rename): the Rename dialog's folder list (what each folder becomes, its
// chapter files, its gaps), then what's left alone and the provider folders removed
defineProps<{ detail: RenamePlan }>()
const p = usePlan()
</script>

<template>
  <div class="d-flex flex-wrap column-gap-3 row-gap-1 mb-2">
    <NameTemplate
      setting="download.manga.name_template"
      :label="t('names.folders')"
      @leave="p.close()"
    />
    <NameTemplate
      setting="download.chapter.name_template"
      :label="t('names.chapters')"
      @leave="p.close()"
    />
  </div>
  <RenameFolders
    v-if="detail.folders?.length"
    :folders="detail.folders"
    filter="all"
    @navigate="p.close()"
  />
  <PlanCounts
    :parts="[
      detail.untitled && t('plan.rename.untitled', detail.untitled),
      detail.unmarked && t('plan.rename.unmarked', detail.unmarked)
    ]"
  />
  <PlanFact v-if="detail.gone?.length" :label="t('plan.rename.removed_once_empty')" class="small"
    ><FileChip v-for="g in detail.gone" :key="g" :path="g" gone
  /></PlanFact>
</template>
