<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import { sourceNames } from '@/composables/format'
import BeforeAfter from './BeforeAfter.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { BackupsDetail } from './types'

const { t } = useI18n()

// filling the backup links (kind backups): per manga the ids it gets, those that differ
// (replaced or kept), the sources nothing gave, a pick, what disagrees or failed
const props = defineProps<{ detail: BackupsDetail }>()
const backups = computed(() => props.detail.backups ?? [])
const replaced = (id: number) => props.detail.replace?.includes(id)
const name = (code: string) => sourceNames[code] ?? code
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.backups.to_set', detail.to_set),
      t('plan.backups.to_fill', { n: detail.fill }),
      detail.conflicts && t('plan.backups.differ', { n: detail.conflicts })
    ]"
  />
  <PlanRows>
    <PlanRow
      v-for="b in backups"
      :key="b.Manga.ID"
      :manga="b.Manga.ID"
      :title="b.Manga.Title"
      expandable
      data-test="backups-row"
    >
      <template #badges>
        <MetaIDBadge
          v-for="(id, code) in b.Fill ?? {}"
          :key="code"
          :source="String(code)"
          :id="id"
        />
        <span
          v-if="b.Conflicts?.length"
          class="badge"
          :class="replaced(b.Manga.ID) ? 'text-bg-info' : 'text-bg-warning'"
          >{{
            replaced(b.Manga.ID)
              ? t('plan.backups.differ_replaced', { n: b.Conflicts.length })
              : t('plan.backups.differ', { n: b.Conflicts.length })
          }}</span
        >
        <span v-if="b.Pick" class="badge text-bg-warning">{{ t('plan.backups.pick') }}</span>
        <span v-if="b.Failed?.length" class="badge text-bg-danger">{{
          t('plan.backups.failed', { n: b.Failed.length })
        }}</span>
      </template>
      <PlanFact label="AniList"><MetaIDBadge source="al" :id="b.AniList" /></PlanFact>
      <PlanFact v-for="c in b.Conflicts ?? []" :key="c.Code" :label="name(c.Code)">
        <BeforeAfter :from="c.Old?.join(', ')" :to="c.New" />
        <span class="text-secondary">{{
          replaced(b.Manga.ID) ? t('plan.backups.replaced') : t('plan.backups.kept')
        }}</span>
      </PlanFact>
      <PlanFact v-if="b.NoKitsu || b.NoMAL" :label="t('plan.backups.not_found')">
        <span v-if="b.NoKitsu" class="badge text-bg-light border">Kitsu</span>
        <span v-if="b.NoMAL" class="badge text-bg-light border">MyAnimeList</span>
      </PlanFact>
      <PlanFact v-if="b.Pick" :label="t('plan.backups.to_pick')">
        <span v-for="c in b.Pick.candidates" :key="c.id + c.from"
          ><MetaIDBadge :source="b.Pick.source" :id="c.id" />
          <span class="text-secondary">{{ t('plan.from') }}</span> <ProviderName :id="c.from"
        /></span>
      </PlanFact>
      <PlanFact v-for="d in b.Disagree ?? []" :key="d" :label="t('plan.backups.disagrees')"
        ><span class="text-warning">{{ d }}</span></PlanFact
      >
      <PlanFact v-for="f in b.Failed ?? []" :key="f" :label="t('plan.fact.failed')"
        ><span class="text-danger">{{ f }}</span></PlanFact
      >
    </PlanRow>
  </PlanRows>
</template>
