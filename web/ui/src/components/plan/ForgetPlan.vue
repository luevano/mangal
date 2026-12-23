<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { Manga } from './types'

const { t } = useI18n()

// forgetting library mangas (kind forget): the library's records go, the files stay
defineProps<{ detail: Manga[] }>()
</script>

<template>
  <PlanCounts :parts="[t('plan.forget.forgotten_n', detail.length), t('plan.forget.files_stay')]" />
  <PlanRows>
    <PlanRow v-for="m in detail" :key="m.ID" :manga="m.ID" :slug="m.Slug ?? ''" :title="m.Title">
      <template #badges
        ><span class="badge text-bg-light border">{{
          t('plan.chapters_n', { n: m.Chapters }, m.Chapters)
        }}</span
        ><span class="badge text-bg-warning">{{ t('plan.forget.forgotten') }}</span></template
      >
    </PlanRow>
  </PlanRows>
</template>
