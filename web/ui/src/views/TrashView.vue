<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import { computed, reactive, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import CrumbActions from '@/components/CrumbActions.vue'
import CodeText from '@/components/CodeText.vue'
import LoadState from '@/components/LoadState.vue'
import TrashFolders from '@/components/TrashFolders.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { batchAt, batchKind } from '@/composables/trash'
import TimeText from '@/components/TimeText.vue'
import SortTh from '@/components/SortTh.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { size } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

crumbs(() => [{ title: t('library.crumb'), to: { name: 'library' } }, { title: t('trash.crumb') }])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/trash')),
  [() => changes.version]
)
const table = useTable(
  computed(() => data.value && [...data.value.batches].reverse()),
  {
    batch: { sort: (b) => b.name },
    chapters: { sort: chapters },
    files: { sort: (b) => b.files },
    size: { sort: (b) => b.size }
  }
)
const pager = usePager(table.rows, 100)

// the open batches: their files, asked for when opened
type Batch = NonNullable<typeof data.value>['batches'][number]
const open = reactive(new Set<string>())
const files = reactive(new Map<string, Batch | string>())
watch(data, () => {
  files.clear()
  for (const name of open) void load(name)
})
async function load(name: string) {
  try {
    const r = await ok(client.GET('/v1/library/trash', { params: { query: { batch: name } } }))
    files.set(name, r.batches[0]!)
  } catch (e) {
    files.set(name, String((e as Error).message ?? e))
  }
}
function toggle(b: Batch) {
  if (!b.files) return
  if (open.delete(b.name)) return
  open.add(b.name)
  if (typeof files.get(b.name) !== 'object') void load(b.name)
}
const loaded = (name: string) => {
  const b = files.get(name)
  return typeof b === 'object' ? b : undefined
}
// the whole row opens it, but its links
function onRow(e: MouseEvent, b: Batch) {
  if (!(e.target as HTMLElement).closest('a, button')) toggle(b)
}
function chapters(b: Batch) {
  return b.folders.reduce((n, f) => n + f.chapters, 0)
}

function empty() {
  plan.open({
    title: t('trash.empty_title'),
    verb: t('plan.verb.empty_the_trash'),
    run: change('POST', '/library/trash/empty')
  })
}
</script>

<template>
  <CrumbActions>
    <button
      v-if="st.allows('POST /v1/library/trash/empty')"
      class="opens btn btn-sm btn-outline-danger"
      :disabled="!data?.files"
      data-test="empty-trash"
      @click="empty"
    >
      {{ t('trash.empty') }}
    </button>
  </CrumbActions>
  <p class="small text-secondary">
    <template v-if="data?.files"
      >{{ t('trash.summary', { files: t('trash.files', data.files), size: size(data.size) }) }}
    </template>
    {{ t('trash.about') }}
  </p>
  <LoadState :error="error" :empty="data && !data.batches.length" :empty-text="t('trash.none')" />
  <!-- there from the start: only its rows are waited for -->
  <template v-if="data ? data.batches.length : !error">
    <table class="table table-sm align-middle" data-test="trash-table">
      <thead>
        <tr>
          <SortTh :t="table" col="batch">{{ t('trash.col.batch') }}</SortTh>
          <th>{{ t('trash.col.what') }}</th>
          <SortTh :t="table" col="chapters" class="d-none d-md-table-cell text-end">{{
            t('trash.col.chapters')
          }}</SortTh
          ><SortTh :t="table" col="files" class="d-none d-md-table-cell text-end">{{
            t('trash.col.files')
          }}</SortTh
          ><SortTh :t="table" col="size" class="text-end">{{ t('trash.col.size') }}</SortTh>
        </tr>
      </thead>
      <tbody v-if="!data">
        <tr>
          <td colspan="5"><LoadState :loading="loading" /></td>
        </tr>
      </tbody>
      <tbody v-for="b in pager.items.value" :key="b.path" :data-test="`batch-${b.name}`">
        <tr :class="{ 'batch-row': b.files }" @click="onRow($event, b)">
          <td class="small batch-when">
            <button
              type="button"
              class="btn btn-sm p-0 me-1 text-secondary border-0"
              :disabled="!b.files"
              :aria-expanded="open.has(b.name)"
              :aria-label="t(open.has(b.name) ? 'common.collapse' : 'common.expand')"
              data-test="batch-open"
              @click="toggle(b)"
            >
              <i class="bi" :class="open.has(b.name) ? 'bi-chevron-down' : 'bi-chevron-right'" />
            </button>
            <TimeText v-if="batchAt(b.name)" :at="batchAt(b.name)" mode="date" />
            <FileChip v-else :path="b.name" />
          </td>
          <td class="small">
            <template v-if="b.op">
              <CodeText
                :code="b.op.summary_code"
                :args="b.op.summary_args"
                :english="b.op.summary"
                :refs="b.op.summary_refs"
              />
              <RouterLink
                v-if="st.allows('GET /v1/ops')"
                class="badge text-bg-light border ms-2"
                :to="{ name: 'ops', query: { op: b.op.id } }"
                :title="t('trash.op_tip')"
                data-test="batch-op"
                ><i class="bi bi-arrow-counterclockwise me-1" />{{
                  t('trash.op', { id: b.op.id })
                }}</RouterLink
              >
            </template>
            <template v-else>
              <span v-if="batchKind(b.name)" class="badge text-bg-light border me-1">{{
                batchKind(b.name)
              }}</span>
              <FileChip v-if="b.folders[0]?.path" :path="b.folders[0].path" />
              <span v-if="b.folders.length > 1" class="text-secondary ms-1">{{
                t('trash.more', { n: b.folders.length - 1 })
              }}</span>
            </template>
          </td>
          <td class="d-none d-md-table-cell text-end">{{ chapters(b) }}</td>
          <td class="d-none d-md-table-cell text-end">{{ b.files }}</td>
          <td class="text-end text-nowrap">{{ size(b.size) }}</td>
        </tr>
        <tr v-if="files.has(b.name) || open.has(b.name)" class="batch-files">
          <td colspan="5" class="p-0 border-0">
            <UnfoldBox :open="open.has(b.name) && files.has(b.name)">
              <div class="p-2">
                <TrashFolders v-if="loaded(b.name)" :folders="loaded(b.name)!.folders" />
                <LoadState v-else :error="String(files.get(b.name))" />
              </div>
            </UnfoldBox>
          </td>
        </tr>
      </tbody>
    </table>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>
</template>

<style scoped>
@media (min-width: 768px) {
  .batch-when {
    white-space: nowrap;
  }
}
.batch-row {
  cursor: pointer;
}
</style>
