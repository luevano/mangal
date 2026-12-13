<script setup lang="ts">
import FileChip from '@/components/FileChip.vue'
import RenameFolders from '@/components/RenameFolders.vue'
import { usePlan } from '@/stores/plan'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import type { RenamePlan } from './types'

// a rename (kind rename): the Rename dialog's folder list (what each folder becomes, its
// chapter files, its gaps), then what's left alone and the provider folders removed
defineProps<{ detail: RenamePlan }>()
const p = usePlan()
</script>

<template>
  <RenameFolders v-if="detail.folders?.length" :folders="detail.folders" filter="all" @navigate="p.close()" />
  <PlanCounts
    :parts="[
      detail.untitled && `${detail.untitled} ${detail.untitled === 1 ? 'chapter file' : 'chapter files'} kept: no chapter title`,
      detail.unmarked && `${detail.unmarked} ${detail.unmarked === 1 ? 'folder' : 'folders'} without a .libmangal.json left alone`
    ]"
  />
  <PlanFact v-if="detail.gone?.length" label="Removed once empty" class="small"><FileChip v-for="g in detail.gone" :key="g" :path="g" gone /></PlanFact>
</template>
