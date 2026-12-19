<script setup lang="ts">
import { useProviders } from '@/stores/providers'
import { versionLabel } from '@/composables/versions'
import BeforeAfter from './BeforeAfter.vue'
import FileChip from '@/components/FileChip.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, chapterNumber, type VersionDetail } from './types'

// a version switch (kind version): the chapter, the version it gets and the one it has;
// a delete: the version that goes to the trash
defineProps<{ detail: VersionDetail }>()
const name = useProviders().name
</script>

<template>
  <PlanRows>
    <PlanRow :manga="detail.manga" :title="`${detail.title}, chapter ${chapterNumber(detail.chapter)}`">
      <template v-if="detail.delete">
        <PlanFact label="Deletes"><span class="badge text-bg-danger" data-test="version-plan-delete">{{ versionLabel(detail.version, name) }}</span> <span class="text-secondary">goes to the trash</span></PlanFact>
        <PlanFact label="File"><FileChip :path="`.versions/${detail.version.file}`" gone /></PlanFact>
        <PlanFact label="In use"><span class="badge text-bg-light border">{{ versionLabel(detail.active, name) }}</span> <span class="text-secondary">stays</span></PlanFact>
      </template>
      <template v-else>
      <PlanFact label="Becomes"><span class="badge text-bg-info">{{ versionLabel(detail.version, name) }}</span></PlanFact>
      <PlanFact label="Now"><span class="badge text-bg-light border">{{ versionLabel(detail.active, name) }}</span> <span class="text-secondary">moves into .versions/</span></PlanFact>
      <PlanFact label="File"><BeforeAfter files :from="base(detail.path)" :to="base(detail.target)" /></PlanFact>
      </template>
    </PlanRow>
  </PlanRows>
</template>
