<script setup lang="ts">
import FileChip from '@/components/FileChip.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, chapterNumber, folderOf, type DeletePlan } from './types'

// deleting a library manga or one chapter (kind delete): what goes to the trash
defineProps<{ detail: DeletePlan }>()
</script>

<template>
  <PlanRows>
    <PlanRow :manga="detail.Manga.ID" :title="detail.Manga.Title">
      <template #badges>
        <span v-if="detail.Missing" class="badge text-bg-warning">folder gone: only forgotten</span>
        <span v-else-if="detail.Download" class="badge text-bg-danger">chapter {{ chapterNumber(detail.Download.Chapter) }} to the trash</span>
        <span v-else class="badge text-bg-danger">{{ detail.Chapters }} chapters to the trash</span>
      </template>
      <div v-if="detail.Download"><FileChip :path="base(detail.Download.Path)" gone /> <span class="text-secondary">{{ detail.Download.Format }}</span></div>
      <div v-else-if="!detail.Missing && detail.Manga.Dir"><FileChip :path="folderOf(detail.Manga)" gone /> <span class="text-secondary">the folder and everything in it, the library forgets the manga</span></div>
    </PlanRow>
  </PlanRows>
  <div v-if="!detail.Missing" class="small text-secondary">The trash and undo bring it back.</div>
</template>
