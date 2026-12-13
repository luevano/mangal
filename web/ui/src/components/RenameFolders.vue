<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import FileChip from '@/components/FileChip.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import BeforeAfter from '@/components/plan/BeforeAfter.vue'
import PlanCounts from '@/components/plan/PlanCounts.vue'
import PlanFact from '@/components/plan/PlanFact.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { changes, filterFolders, folderSummary, hasGaps, splitPath, type FolderFilter, type RenameFolder } from '@/composables/renames'

// what each manga folder becomes (its new name, its provider folder, its chapter files) and
// what it lacks: the rename preview's list, also the rename plan's; navigate: a library
// manga's link was followed (the dialog closes)
const props = withDefaults(defineProps<{ folders: RenameFolder[]; loading?: boolean; filter?: FolderFilter }>(), { filter: 'changes' })
const emit = defineEmits<{ navigate: [] }>()

const by = ref<FolderFilter>(props.filter)
const shown = computed(() => filterFolders(props.folders, by.value))
const n = computed(() => folderSummary(props.folders))
</script>

<template>
  <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
    <span v-if="loading" class="small text-secondary me-auto" data-test="folder-summary">Working out the names…</span>
    <PlanCounts
      v-else
      class="me-auto mb-0"
      data-test="folder-summary"
      :parts="[`${n.renamed} renamed`, `${n.moved} moved to another provider folder`, n.chapters && `${n.chapters} only chapter files`, n.gaps && `${n.gaps} with gaps`, n.unchanged && `${n.unchanged} unchanged`]"
    />
    <div class="btn-group btn-group-sm" role="group" aria-label="Show">
      <button
        v-for="f in ['changes', 'gaps', 'all'] as const"
        :key="f"
        type="button"
        class="btn btn-outline-secondary"
        :class="{ active: by === f }"
        :aria-pressed="by === f"
        :data-test="`folder-filter-${f}`"
        @click="by = f"
      >
        {{ f === 'changes' ? 'Changes' : f === 'gaps' ? 'Gaps' : 'All' }}
      </button>
    </div>
  </div>
  <div v-if="!loading && !shown.length" class="small text-secondary">
    {{ by === 'changes' ? 'Every folder has its name already.' : by === 'gaps' ? 'No folder lacks anything.' : 'No manga folders.' }}
  </div>
  <PlanRows v-else data-test="folder-renames">
    <PlanRow v-for="f in shown" :key="f.from" expandable data-test="folder-row">
      <template #title>
        <template v-if="f.renamed">
          <span class="text-secondary">{{ splitPath(f.from)[1] }}</span> → <MarkedChange :from="splitPath(f.from)[1]" :to="splitPath(f.to)[1]" />
        </template>
        <template v-else>{{ splitPath(f.from)[1] }}</template>
      </template>
      <template #badges>
        <span v-if="f.moved" class="badge text-bg-info" title="Moves to another provider folder"><i class="bi bi-folder-symlink me-1" />{{ splitPath(f.from)[0] || '(top)' }} → {{ splitPath(f.to)[0] || '(top)' }}</span>
        <span v-if="f.chapters?.length" class="badge text-bg-secondary">{{ f.chapters.length }} chapter files</span>
        <span v-if="f.skip" class="badge text-bg-danger">not renamed</span>
        <span v-if="f.gaps?.length" class="badge text-bg-warning">{{ f.gaps.length }} {{ f.gaps.length === 1 ? 'gap' : 'gaps' }}</span>
        <span v-if="!changes(f) && !hasGaps(f)" class="badge text-bg-light border">unchanged</span>
      </template>
      <div data-test="folder-detail">
        <PlanFact label="From"><FileChip :path="f.from" /></PlanFact>
        <PlanFact v-if="f.to !== f.from" label="To">
          <FileChip :path="f.to"
            ><template v-if="splitPath(f.to)[0]"><MarkedChange :from="splitPath(f.from)[0]" :to="splitPath(f.to)[0]" />/</template><MarkedChange :from="splitPath(f.from)[1]" :to="splitPath(f.to)[1]"
          /></FileChip>
        </PlanFact>
        <PlanFact v-if="f.skip" label="Not renamed"><span class="text-danger">{{ f.skip }}</span></PlanFact>
        <PlanFact label="Named from">
          <MetaIDBadge v-if="f.metadata_code && f.metadata_id" :source="f.metadata_code" :id="f.metadata_id" />
          <span v-else>the fallback template: no metadata</span>
          <RouterLink v-if="f.manga" :to="{ name: 'library-manga', params: { id: f.manga } }" @click="emit('navigate')">library manga {{ f.manga }}</RouterLink>
        </PlanFact>
        <ul v-if="f.gaps?.length" class="list-unstyled mb-1" data-test="folder-gaps">
          <li v-for="g in f.gaps" :key="g.kind + g.message"><i class="bi bi-exclamation-triangle text-warning me-1" />{{ g.message }}</li>
        </ul>
        <PlanFact v-if="f.chapters?.length" label="Chapter files">
          <ul class="list-unstyled mb-0">
            <li v-for="c in f.chapters" :key="c.from">
              <template v-if="c.skip"><FileChip :path="c.from" /> <span class="text-danger">kept: {{ c.skip }}</span></template>
              <BeforeAfter v-else files :from="c.from" :to="c.to" />
            </li>
          </ul>
        </PlanFact>
      </div>
    </PlanRow>
  </PlanRows>
</template>
