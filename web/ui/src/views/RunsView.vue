<script setup lang="ts">
import TimeText from '@/components/TimeText.vue'
import GoToRow from '@/components/GoToRow.vue'
import client, { ok } from '@/api/client'
import LoadState from '@/components/LoadState.vue'
import SortTh from '@/components/SortTh.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { crumbs } from '@/stores/crumbs'
import { useWatches } from '@/stores/watches'
import { useI18n } from 'vue-i18n'
import { runKind } from '@/composables/jobs'

const { t } = useI18n()
crumbs(() => [
  { title: t('jobs.runs.watches'), to: { name: 'watches' } },
  { title: t('jobs.runs.title') }
])
const watches = useWatches()
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/runs', { params: { query: { limit: 0 } } })),
  [() => watches.runsVersion]
)
const table = useTable(
  data,
  {
    run: { sort: (r) => r.id },
    kind: { sort: (r) => r.kind, filter: (r) => r.kind },
    started: { sort: (r) => r.started },
    finished: { sort: (r) => r.finished },
    watches: { sort: (r) => r.watches },
    new: { sort: (r) => r.new_chapters },
    errors: { sort: (r) => r.errors }
  },
  '',
  false,
  '-started'
)
const pager = usePager(table.rows, 100)
</script>

<template>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.length"
    :empty-text="t('jobs.runs.none')"
  />
  <table v-if="data?.length" class="table table-sm">
    <thead>
      <tr>
        <SortTh :t="table" col="run">{{ t('jobs.runs.run') }}</SortTh
        ><SortTh :t="table" col="kind">{{ t('ops.kind') }}</SortTh
        ><SortTh :t="table" col="started">{{ t('jobs.runs.started') }}</SortTh
        ><SortTh :t="table" col="finished">{{ t('jobs.runs.finished') }}</SortTh
        ><SortTh :t="table" col="watches" class="text-end">{{ t('jobs.runs.watches') }}</SortTh
        ><SortTh :t="table" col="new" class="text-end">{{ t('jobs.runs.new') }}</SortTh
        ><SortTh :t="table" col="errors" class="text-end">{{ t('jobs.runs.errors') }}</SortTh>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow
        v-for="r in pager.items.value"
        :key="r.id"
        :to="{ name: 'run', params: { id: r.id } }"
        :label="t('jobs.runs.go_to', { id: r.id })"
        data-test="run-row"
      >
        <td>#{{ r.id }}</td>
        <td class="small">{{ runKind(r.kind) }}</td>
        <td class="small"><TimeText :at="r.started" mode="date" /></td>
        <td class="small">
          <TimeText :at="r.finished" mode="date" :none="t('jobs.runs.running')" />
        </td>
        <td class="text-end">{{ r.watches }}</td>
        <td class="text-end">{{ r.new_chapters }}</td>
        <td class="text-end" :class="{ 'text-danger': r.errors }">{{ r.errors }}</td>
      </GoToRow>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>
