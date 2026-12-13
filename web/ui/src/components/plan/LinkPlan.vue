<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import { usePlan } from '@/stores/plan'
import BeforeAfter from './BeforeAfter.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { rel, type LinkDetail } from './types'

// binding a library manga to metadata ids (kind link): per site old → new, the primary, the
// folder's rename, the marker, the bindings and watches that follow, others that have the id
const props = defineProps<{ detail: LinkDetail }>()
const lp = computed(() => props.detail.Plan)
const found = (code: string) => props.detail.Checked?.find((c) => c.Code === code)?.Found
const p = usePlan()
</script>

<template>
  <PlanRows>
    <PlanRow :manga="lp.Info.Manga.ID" :title="lp.Info.Manga.Title">
      <table v-if="lp.Changes?.length" class="table table-sm small align-middle mb-1" data-test="link-changes">
        <tbody>
          <tr v-for="c in lp.Changes" :key="c.Code">
            <td class="col-fit"><MetaIDBadge v-if="c.New" :source="c.Code" :id="c.New" /><span v-else class="badge text-bg-light border">{{ c.Code }}</span></td>
            <td><BeforeAfter :from="c.Old?.join(', ')" :to="c.New" none="removed" /></td>
            <td class="text-secondary">{{ found(c.Code) }}</td>
          </tr>
        </tbody>
      </table>
      <PlanFact v-if="lp.Primary" label="Primary"><BeforeAfter :from="lp.WasPrimary || undefined" :to="lp.Primary" /></PlanFact>
      <PlanFact v-if="lp.Rename" label="Folder"><BeforeAfter files :from="rel(lp.Rename.From, lp.Root)" :to="rel(lp.Rename.To, lp.Root)" /></PlanFact>
      <PlanFact v-else-if="lp.RenameNote" label="Folder"><span class="text-secondary">{{ lp.RenameNote }}</span></PlanFact>
      <PlanFact v-if="lp.Marker" label=".libmangal.json"><span class="badge text-bg-secondary">gets the ids</span></PlanFact>
      <PlanFact v-if="lp.Bindings?.length" label="Bindings"><span class="badge text-bg-info">{{ lp.Bindings.length }} provider mangas rebound</span></PlanFact>
      <PlanFact v-for="w in lp.Watches ?? []" :key="w.Watch.id" label="Watch">
        {{ w.Watch.title }} <BeforeAfter :from="w.Has" :to="w.Want" />
      </PlanFact>
      <PlanFact v-for="o in lp.Others ?? []" :key="o.Manga.ID" label="Same manga">
        <RouterLink :to="{ name: 'library-manga', params: { id: o.Manga.ID } }" @click="p.close()">{{ o.Manga.Title }}</RouterLink>
        <span class="text-secondary">has <MetaIDBadge :source="o.Code" :id="o.ID" />: merge them</span>
      </PlanFact>
    </PlanRow>
  </PlanRows>
</template>
