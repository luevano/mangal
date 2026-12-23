<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import MangaChip from '@/components/MangaChip.vue'
import FileChip from '@/components/FileChip.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import BeforeAfter from '@/components/plan/BeforeAfter.vue'
import PlanCounts from '@/components/plan/PlanCounts.vue'
import PlanFact from '@/components/plan/PlanFact.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import {
  changes,
  filterFolders,
  folderSummary,
  hasGaps,
  splitPath,
  type FolderFilter,
  type RenameFolder
} from '@/composables/renames'

// what each manga folder becomes (its new name, its provider folder, its chapter files) and
// what it lacks: the rename preview's list, also the rename plan's; navigate: a library
// manga's link was followed (the dialog closes)
const props = withDefaults(
  defineProps<{ folders: RenameFolder[]; loading?: boolean; filter?: FolderFilter }>(),
  { filter: 'changes' }
)
const emit = defineEmits<{ navigate: [] }>()

const { t } = useI18n()
const by = ref<FolderFilter>(props.filter)
const shown = computed(() => filterFolders(props.folders, by.value))
const n = computed(() => folderSummary(props.folders))
</script>

<template>
  <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
    <span v-if="loading" class="small text-secondary me-auto" data-test="folder-summary">{{
      t('rename.working')
    }}</span>
    <PlanCounts
      v-else
      class="me-auto mb-0"
      data-test="folder-summary"
      :parts="[
        t('rename.count.renamed', { n: n.renamed }),
        t('rename.count.moved', { n: n.moved }),
        n.chapters && t('rename.count.chapters', { n: n.chapters }, n.chapters),
        n.gaps && t('rename.count.gaps', { n: n.gaps }),
        n.unchanged && t('rename.count.unchanged', { n: n.unchanged })
      ]"
    />
    <div
      v-if="folders.length > 1"
      class="btn-group btn-group-sm"
      role="group"
      :aria-label="t('rename.show')"
    >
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
        {{ t(`rename.filter.${f}`) }}
      </button>
    </div>
  </div>
  <div v-if="!loading && !shown.length" class="small text-secondary">
    {{ t(`rename.empty.${by}`) }}
  </div>
  <PlanRows v-else data-test="folder-renames">
    <!-- a manga's own rename: nothing to unfold -->
    <PlanRow
      v-for="f in shown"
      :key="f.from"
      expandable
      :opened="folders.length === 1"
      data-test="folder-row"
    >
      <template #title>
        <template v-if="f.renamed">
          <span class="text-secondary">{{ splitPath(f.from)[1] }}</span> →
          <MarkedChange :from="splitPath(f.from)[1]" :to="splitPath(f.to)[1]" />
        </template>
        <template v-else>{{ splitPath(f.from)[1] }}</template>
      </template>
      <template #badges>
        <span v-if="f.moved" class="badge text-bg-info" :title="t('rename.moved_tip')"
          ><i class="bi bi-folder-symlink me-1" />{{ splitPath(f.from)[0] || t('rename.top') }} →
          {{ splitPath(f.to)[0] || t('rename.top') }}</span
        >
        <span v-if="f.chapters?.length" class="badge text-bg-secondary">{{
          t('rename.chapter_files', { n: f.chapters.length }, f.chapters.length)
        }}</span>
        <span v-if="f.skip" class="badge text-bg-danger">{{ t('rename.not_renamed') }}</span>
        <span v-if="f.gaps?.length" class="badge text-bg-warning">{{
          t('rename.gaps', f.gaps.length)
        }}</span>
        <span v-if="!changes(f) && !hasGaps(f)" class="badge text-bg-light border">{{
          t('rename.unchanged')
        }}</span>
      </template>
      <div data-test="folder-detail">
        <PlanFact :label="t('rename.from')"><FileChip :path="f.from" /></PlanFact>
        <PlanFact v-if="f.to !== f.from" :label="t('rename.to')">
          <FileChip :path="f.to"
            ><template v-if="splitPath(f.to)[0]"
              ><MarkedChange :from="splitPath(f.from)[0]" :to="splitPath(f.to)[0]" />/</template
            ><MarkedChange :from="splitPath(f.from)[1]" :to="splitPath(f.to)[1]"
          /></FileChip>
        </PlanFact>
        <PlanFact v-if="f.skip" :label="t('rename.not_renamed_label')"
          ><span class="text-danger">{{ f.skip }}</span></PlanFact
        >
        <PlanFact :label="t('rename.named_from')">
          <MetaIDBadge
            v-if="f.metadata_code && f.metadata_id"
            :source="f.metadata_code"
            :id="f.metadata_id"
          />
          <span v-else>{{ t('rename.fallback') }}</span>
          <MangaChip v-if="f.manga" :id="f.manga" @navigate="emit('navigate')" />
        </PlanFact>
        <ul v-if="f.gaps?.length" class="list-unstyled mb-1" data-test="folder-gaps">
          <li v-for="g in f.gaps" :key="g.kind + g.message">
            <i class="bi bi-exclamation-triangle text-warning me-1" />{{ g.message }}
          </li>
        </ul>
        <PlanFact v-if="f.chapters?.length" :label="t('rename.chapter_files_label')">
          <ul class="list-unstyled mb-0">
            <li v-for="c in f.chapters" :key="c.from">
              <template v-if="c.skip"
                ><FileChip :path="c.from" />
                <span class="text-danger">{{ t('rename.kept', { why: c.skip }) }}</span></template
              >
              <BeforeAfter v-else files :from="c.from" :to="c.to" />
            </li>
          </ul>
        </PlanFact>
      </div>
    </PlanRow>
  </PlanRows>
</template>
