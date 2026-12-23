<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import PlanSource from './PlanSource.vue'
import SourceOutcome from './SourceOutcome.vue'
import BeforeAfter from './BeforeAfter.vue'
import type { SourcesDetail } from './types'

const { t } = useI18n()

// linking library mangas to MangaDex by AniList id (kind sources): per manga what was
// found (linked, a pick, none, under another provider's folder, failed)
defineProps<{ detail: SourcesDetail }>()
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.sources.linked_n', { n: detail.linked }),
      detail.picks && t('plan.sources.to_pick_n', { n: detail.picks }),
      detail.none && t('plan.sources.not_on_mangadex_n', { n: detail.none }),
      detail.elsewhere && t('plan.sources.elsewhere_n', { n: detail.elsewhere }),
      detail.failed && t('plan.backups.failed', { n: detail.failed })
    ]"
  />
  <PlanRows>
    <PlanRow
      v-for="r in detail.results ?? []"
      :key="r.manga"
      :manga="r.manga"
      :title="r.title"
      data-test="sources-row"
    >
      <template #badges>
        <MetaIDBadge source="al" :id="r.anilist" />
        <span v-if="r.error" class="badge text-bg-danger">{{ t('plan.sources.failed') }}</span>
        <span v-else-if="r.provider" class="badge text-bg-success">{{
          t('plan.sources.linked')
        }}</span>
        <span v-else-if="r.elsewhere" class="badge text-bg-warning">{{
          t('plan.sources.elsewhere')
        }}</span>
        <span v-else-if="r.candidates?.length" class="badge text-bg-warning">{{
          r.dismissed ? t('plan.sources.pick_dismissed') : t('plan.sources.to_pick')
        }}</span>
        <span v-else class="badge text-bg-light border">{{
          t('plan.sources.not_on_mangadex')
        }}</span>
      </template>
      <PlanFact v-if="r.provider && r.to" :label="t('plan.sources.linked_to')"
        ><PlanSource :id="r.to.id" :provider="r.provider" :title="r.to.title" />
        {{ r.to.title }}</PlanFact
      >
      <PlanFact v-if="r.outcome" :label="t('plan.move.title')"
        ><BeforeAfter :from="r.title" :to="r.outcome.title"
      /></PlanFact>
      <PlanFact v-if="r.folder" :label="t('plan.fact.folder')"
        ><FileChip :path="r.folder"
      /></PlanFact>
      <SourceOutcome v-if="r.outcome" :outcome="r.outcome" :manga="r.manga" />
      <PlanFact v-if="r.watch" :label="t('plan.fact.watch')"
        ><span class="badge text-bg-info">{{ t('plan.sources.relinked') }}</span></PlanFact
      >
      <PlanFact v-if="r.elsewhere" :label="t('plan.sources.folder_under')"
        ><ProviderName :id="r.elsewhere" />
        <span class="text-secondary">{{ t('plan.sources.not_linked_by_itself') }}</span></PlanFact
      >
      <PlanFact v-for="c in r.candidates ?? []" :key="c.id" :label="t('plan.sources.candidate')">
        {{ c.title || c.id }} <span class="text-secondary">{{ c.id }}</span>
        <span v-if="c.chapters" class="badge text-bg-light border">{{
          t(
            'plan.chapters_n',
            { n: c.chapters < 0 ? '?' : c.chapters },
            c.chapters < 0 ? 2 : c.chapters
          )
        }}</span>
        <span v-if="c.hint" class="badge text-bg-light border">{{ c.hint }}</span>
      </PlanFact>
      <div v-if="r.error" class="text-danger">{{ r.error }}</div>
    </PlanRow>
  </PlanRows>
</template>
