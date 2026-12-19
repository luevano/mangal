<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import MangaChip from '@/components/MangaChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import { usePlan } from '@/stores/plan'
import BeforeAfter from './BeforeAfter.vue'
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
      <table
        v-if="lp.Changes?.length"
        class="table table-sm small align-middle mb-1"
        data-test="link-changes"
      >
        <tbody>
          <tr v-for="c in lp.Changes" :key="c.Code">
            <td class="col-fit">
              <MetaIDBadge v-if="c.New" :source="c.Code" :id="c.New" /><span
                v-else
                class="badge text-bg-light border"
                >{{ c.Code }}</span
              >
            </td>
            <td>
              <BeforeAfter :from="c.Old?.join(', ')" :to="c.New" :none="t('plan.link.unbound')" />
            </td>
            <td class="text-secondary">{{ found(c.Code) }}</td>
          </tr>
        </tbody>
      </table>
      <PlanFact v-if="lp.Primary" :label="t('plan.fact.primary')"
        ><BeforeAfter :from="lp.WasPrimary || undefined" :to="lp.Primary"
      /></PlanFact>
      <PlanFact v-if="lp.Rename" :label="t('plan.fact.folder')"
        ><BeforeAfter files :from="rel(lp.Rename.From, lp.Root)" :to="rel(lp.Rename.To, lp.Root)"
      /></PlanFact>
      <PlanFact v-else-if="lp.RenameNote" :label="t('plan.fact.folder')"
        ><span class="text-secondary">{{ lp.RenameNote }}</span></PlanFact
      >
      <PlanFact v-if="lp.Marker" label=".libmangal.json"
        ><span class="badge text-bg-secondary">{{ t('plan.bind.marker_gets_ids') }}</span></PlanFact
      >
      <PlanFact v-if="lp.Bindings?.length" :label="t('plan.fact.bindings')"
        ><span class="badge text-bg-info">{{
          t('plan.link.rebound', { n: lp.Bindings.length })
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
