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
import CodeText from '@/components/CodeText.vue'

const { t } = useI18n()

crumbs(() => [
  { title: t('ops.library'), to: { name: 'library' } },
  { title: t('common.operations') }
])
const route = useRoute()
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/ops', { params: { query: { limit: 0 } } })),
  [() => changes.version]
)
const table = useTable(
  data,
  {
    id: { sort: (o) => o.id },
    kind: { sort: (o) => o.kind, filter: (o) => o.kind },
    summary: { sort: (o) => o.summary },
    when: { sort: (o) => o.started }
  },
  '',
  false,
  '-id'
)
const pager = usePager(table.rows, 100)

function undo(o: Op) {
  plan.open({
    title: t('ops.undo_title', { kind: o.kind, id: o.id }),
    verb: t('plan.verb.undo'),
    run: change('POST', `/ops/${o.id}/undo`)
  })
}
</script>

<template>
  <p class="small text-secondary">{{ t('ops.about') }}</p>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.length"
    :empty-text="t('ops.none')"
  />
  <table v-if="data?.length" class="table table-sm" data-test="ops-table">
    <thead>
      <tr>
        <SortTh :t="table" col="id">#</SortTh
        ><SortTh :t="table" col="kind">{{ t('ops.kind') }}</SortTh
        ><SortTh :t="table" col="summary">{{ t('ops.summary') }}</SortTh
        ><SortTh :t="table" col="when" class="d-none d-md-table-cell">{{ t('ops.when') }}</SortTh>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <tr
        v-for="o in pager.items.value"
        :key="o.id"
        :class="{ 'table-active': String(o.id) === String(route.query.op) }"
      >
        <td>{{ o.id }}</td>
        <td>
          <span class="badge text-bg-light border">{{ o.kind }}</span>
        </td>
        <td class="small">
          <CodeText
            :code="o.summary_code"
            :args="o.summary_args"
            :english="o.summary"
            :refs="o.summary_refs"
          />
          <span v-if="o.error" class="text-danger"> · {{ o.error }}</span>
          <span v-if="o.interfered" class="text-warning"> · {{ o.interfered }}</span>
        </td>
        <td class="d-none d-md-table-cell small">
          <TimeText :at="o.started" mode="date" /><span v-if="o.origin" class="text-secondary">
            · {{ o.origin }}</span
          >
        </td>
        <td class="text-end">
          <i18n-t
            v-if="o.undone"
            keypath="ops.undone"
            tag="span"
            class="small text-secondary"
            scope="global"
            ><template #at><TimeText :at="o.undone" mode="date" /></template
          ></i18n-t>
          <button
            v-else-if="st.allows('POST /v1/ops/{id}/undo')"
            class="opens btn btn-sm btn-outline-secondary py-0"
            data-test="undo"
            @click="undo(o)"
          >
            {{ t('common.undo') }}
          </button>
        </td>
      </tr>
    </tbody>
  </table>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
</template>
