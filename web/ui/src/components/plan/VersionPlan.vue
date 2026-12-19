<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useProviders } from '@/stores/providers'
import { versionLabel } from '@/composables/versions'
import BeforeAfter from './BeforeAfter.vue'
import FileChip from '@/components/FileChip.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, chapterNumber, type VersionDetail } from './types'

const { t } = useI18n()

// a version switch (kind version): the chapter, the version it gets and the one it has;
// a delete: the version that goes to the trash
defineProps<{ detail: VersionDetail }>()
const name = useProviders().name
</script>

<template>
  <PlanRows>
    <PlanRow
      :manga="detail.manga"
      :title="t('plan.version.title', { title: detail.title, n: chapterNumber(detail.chapter) })"
    >
      <template v-if="detail.delete">
        <PlanFact :label="t('plan.delete.deletes')"
          ><span class="badge text-bg-danger" data-test="version-plan-delete">{{
            versionLabel(detail.version, name)
          }}</span>
          <span class="text-secondary">{{ t('plan.version.to_trash') }}</span></PlanFact
        >
        <PlanFact :label="t('plan.version.file')"
          ><FileChip :path="`.versions/${detail.version.file}`" gone
        /></PlanFact>
        <PlanFact :label="t('plan.version.in_use')"
          ><span class="badge text-bg-light border">{{ versionLabel(detail.active, name) }}</span>
          <span class="text-secondary">{{ t('plan.version.stays') }}</span></PlanFact
        >
      </template>
      <template v-else>
        <PlanFact :label="t('plan.version.becomes')"
          ><span class="badge text-bg-info">{{
            versionLabel(detail.version, name)
          }}</span></PlanFact
        >
        <PlanFact :label="t('plan.version.now')"
          ><span class="badge text-bg-light border">{{ versionLabel(detail.active, name) }}</span>
          <span class="text-secondary">{{ t('plan.version.moves_into_versions') }}</span></PlanFact
        >
        <PlanFact :label="t('plan.version.file')"
          ><BeforeAfter files :from="base(detail.path)" :to="base(detail.target)"
        /></PlanFact>
      </template>
    </PlanRow>
  </PlanRows>
</template>
