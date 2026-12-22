<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import { computed } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import CrumbActions from '@/components/CrumbActions.vue'
import LoadState from '@/components/LoadState.vue'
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
  computed(() => data.value?.batches),
  {
    batch: { sort: (b) => b.name },
    files: { sort: (b) => b.files },
    size: { sort: (b) => b.size }
  }
)
const pager = usePager(table.rows, 100)

// a batch is named by when it was made, and what made it when it's not an operation's
// (2026-12-18 18-26-50 versions)
const stamp = /^(\d{4}-\d\d-\d\d)[ T_](\d\d)-(\d\d)-(\d\d)(?:\D|$)/
function batchAt(name: string) {
  const m = stamp.exec(name)
  return m ? new Date(`${m[1]}T${m[2]}:${m[3]}:${m[4]}`).toISOString() : undefined
}
const batchKind = (name: string) => (stamp.test(name) ? name.slice(19).trim() : '')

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
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.batches.length"
    :empty-text="t('trash.none')"
  />
  <template v-if="data?.batches.length">
    <p class="small text-secondary">
      {{ t('trash.summary', { files: t('trash.files', data.files), size: size(data.size) }) }}
    </p>
    <table class="table table-sm">
      <thead>
        <tr>
          <SortTh :t="table" col="batch">{{ t('trash.col.batch') }}</SortTh
          ><SortTh :t="table" col="files" class="text-end">{{ t('trash.col.files') }}</SortTh
          ><SortTh :t="table" col="size" class="text-end">{{ t('trash.col.size') }}</SortTh>
        </tr>
      </thead>
      <tbody>
        <tr v-for="b in pager.items.value" :key="b.path">
          <td class="small">
            <TimeText v-if="batchAt(b.name)" :at="batchAt(b.name)" mode="date" />
            <FileChip v-else :path="b.name" />
            <span v-if="batchKind(b.name)" class="badge text-bg-light border ms-2">{{
              batchKind(b.name)
            }}</span>
          </td>
          <td class="text-end">{{ b.files }}</td>
          <td class="text-end">{{ size(b.size) }}</td>
        </tr>
      </tbody>
    </table>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>
</template>
