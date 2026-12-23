<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import MangaChip from '@/components/MangaChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import { usePlan } from '@/stores/plan'
import FileChip from '@/components/FileChip.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import SiteText from '@/components/SiteText.vue'
import { sourceNames } from '@/composables/format'
import BeforeAfter from './BeforeAfter.vue'
import ChangeRow from './ChangeRow.vue'
import ChangeTable from './ChangeTable.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { rel, type LinkDetail } from './types'

const { t } = useI18n()

// binding a library manga to metadata ids (kind link): per site old → new, the primary, the
// folder's rename, the marker, the bindings and watches that follow, others that have the id
const props = defineProps<{ detail: LinkDetail }>()
const lp = computed(() => props.detail.Plan)
const found = (code: string) => props.detail.Checked?.find((c) => c.Code === code)?.Found
const p = usePlan()
</script>

<template>
  <PlanRows>
    <PlanRow
      :manga="lp.Info.Manga.ID"
      :slug="lp.Info.Manga.Slug ?? ''"
      :title="lp.Info.Manga.Title"
    >
      <ChangeTable v-if="lp.Changes?.length || lp.Primary || lp.Rename">
        <ChangeRow
          v-for="c in lp.Changes ?? []"
          :key="c.Code"
          :label="sourceNames[c.Code] ?? c.Code"
          data-test="link-changes"
        >
          <template #now
            ><MetaIDBadge v-for="id in c.Old ?? []" :key="id" :source="c.Code" :id="id" /><span
              v-if="!c.Old?.length"
              class="text-secondary"
              >{{ t('plan.none') }}</span
            ></template
          >
          <template #after
            ><MetaIDBadge v-if="c.New" :source="c.Code" :id="c.New" /><span
              v-else
              class="badge text-bg-danger"
              >{{ t('plan.link.unbound') }}</span
            >
            <span v-if="found(c.Code)" class="ms-2 text-secondary">{{
              found(c.Code)
            }}</span></template
          >
        </ChangeRow>
        <ChangeRow
          v-if="lp.Primary"
          :label="t('plan.fact.primary')"
          :same="lp.WasPrimary === lp.Primary"
        >
          <template #now
            ><SiteText
              :text="
                lp.WasPrimary ? (sourceNames[lp.WasPrimary] ?? lp.WasPrimary) : t('plan.none')
              "
          /></template>
          <template #after><SiteText :text="sourceNames[lp.Primary] ?? lp.Primary" /></template>
        </ChangeRow>
        <ChangeRow v-if="lp.Rename" :label="t('plan.fact.folder')">
          <template #now><FileChip :path="rel(lp.Rename.From, lp.Root)" gone /></template>
          <template #after
            ><FileChip :path="rel(lp.Rename.To, lp.Root)"
              ><MarkedChange
                :from="rel(lp.Rename.From, lp.Root)"
                :to="rel(lp.Rename.To, lp.Root)" /></FileChip
          ></template>
        </ChangeRow>
      </ChangeTable>
      <PlanFact v-if="!lp.Rename && lp.RenameNote" :label="t('plan.fact.folder')"
        ><span class="text-secondary">{{ lp.RenameNote }}</span></PlanFact
      >
      <PlanFact v-if="lp.Marker" label=".libmangal.json"
        ><span class="badge text-bg-secondary">{{ t('plan.bind.marker_gets_ids') }}</span></PlanFact
      >
      <PlanFact v-if="lp.Bindings?.length" :label="t('plan.fact.bindings')"
        ><span class="badge text-bg-info">{{
          t('plan.link.rebound', { n: lp.Bindings.length }, lp.Bindings.length)
        }}</span></PlanFact
      >
      <PlanFact v-for="w in lp.Watches ?? []" :key="w.Watch.id" :label="t('plan.fact.watch')">
        {{ w.Watch.title }} <BeforeAfter :from="w.Has" :to="w.Want" />
      </PlanFact>
      <PlanFact v-for="o in lp.Others ?? []" :key="o.Manga.ID" :label="t('plan.link.same_manga')">
        <MangaChip :id="o.Manga.ID" :title="o.Manga.Title" @navigate="p.close()" />
        <span class="text-secondary"
          >{{ t('plan.link.has') }} <MetaIDBadge :source="o.Code" :id="o.ID" />{{
            t('plan.link.merge_them')
          }}</span
        >
      </PlanFact>
    </PlanRow>
  </PlanRows>
</template>
