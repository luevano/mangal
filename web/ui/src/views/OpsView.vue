<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TimeText from '@/components/TimeText.vue'
import { useRoute } from 'vue-router'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { Op } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import SortTh from '@/components/SortTh.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'

const { t } = useI18n()

crumbs(() => [{ title: 'Library', to: { name: 'library' } }, { title: 'Operations' }])
const route = useRoute()
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const { data, loading, error } = useLoad(() => ok(client.GET('/v1/ops', { params: { query: { limit: 0 } } })), [() => changes.version])
const table = useTable(data, {
  id: { sort: (o) => o.id },
  kind: { sort: (o) => o.kind, filter: (o) => o.kind },
  summary: { sort: (o) => o.summary },
  when: { sort: (o) => o.started }
}, '', false, '-id')
const pager = usePager(table.rows, 100)

function undo(o: Op) {
  plan.open({ title: `Undo ${o.kind} #${o.id}`, verb: t('plan.verb.undo'), run: change('POST', `/ops/${o.id}/undo`) })
}
</script>

<template>
  <p class="small text-secondary">The journal: every library change, newest first. Undo restores the snapshot and the files.</p>
  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.length" empty-text="No operations yet." />
  <table v-if="data?.length" class="table table-sm" data-test="ops-table">
    <thead><tr><SortTh :t="table" col="id">#</SortTh><SortTh :t="table" col="kind">Kind</SortTh><SortTh :t="table" col="summary">Summary</SortTh><SortTh :t="table" col="when" class="d-none d-md-table-cell">When</SortTh><th></th></tr></thead>
    <tbody>
      <tr v-for="o in pager.items.value" :key="o.id" :class="{ 'table-active': String(o.id) === String(route.query.op) }">
        <td>{{ o.id }}</td>
        <td>{{ o.kind }}</td>
        <td class="small">
          {{ o.summary }}
          <span v-if="o.error" class="text-danger"> · {{ o.error }}</span>
          <span v-if="o.interfered" class="text-warning"> · {{ o.interfered }}</span>
        </td>
        <td class="d-none d-md-table-cell small">
          <TimeText :at="o.started" mode="date" /><span v-if="o.origin" class="text-secondary"> · {{ o.origin }}</span>
        </td>
        <td class="text-end">
          <span v-if="o.undone" class="small text-secondary">undone <TimeText :at="o.undone" mode="date" /></span>
          <button v-else-if="st.allows('POST /v1/ops/{id}/undo')" class="opens btn btn-sm btn-outline-secondary py-0" data-test="undo" @click="undo(o)">Undo</button>
        </td>
      </tr>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>
