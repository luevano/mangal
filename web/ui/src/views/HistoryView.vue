<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import GoToRow from '@/components/GoToRow.vue'
import { mangaRoute } from '@/composables/mangaRoute'
import PagerNav from '@/components/PagerNav.vue'
import TimeText from '@/components/TimeText.vue'
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { operations } from '@/api/mangal'
import type { Read } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import SortTh from '@/components/SortTh.vue'
import { useLoad } from '@/composables/useLoad'
import { useTable, type Table } from '@/composables/useTable'
import { num } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import ProviderName from '@/components/ProviderName.vue'

const { t } = useI18n()

crumbs(() => [{ title: t('history.crumb') }])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const offset = ref(0)
const pageSize = 100
// the server sorts and filters the whole history by the columns, and pages it
const providers = useProviders()
const providerName = providers.name
const table: Table<Read> = useTable(
  computed(() => data.value?.reads),
  {
    manga: { sort: (r) => r.manga_title },
    chapter: { sort: (r) => r.chapter },
    provider: {
      sort: (r) => r.provider,
      filter: (r) => r.provider,
      all: () => data.value?.providers,
      counts: () => data.value?.counts?.provider,
      label: providerName,
      provider: true
    },
    times: { sort: (r) => r.count },
    last: { sort: (r) => r.last }
  },
  '',
  true,
  '-last'
)
type HistorySort = NonNullable<operations['listHistory']['parameters']['query']>['sort']
const params = computed(() => ({
  limit: pageSize,
  offset: offset.value,
  sort: table.server.value.sort as HistorySort,
  hide_provider: table.server.value.hide.provider
}))
watch(
  () => JSON.stringify(table.server.value),
  () => (offset.value = 0)
)
const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/history', { params: { query: params.value } })),
  [params, () => changes.version]
)

function forget(r: Read) {
  plan.open({
    title: t('history.forget_title', { title: r.manga_title }),
    verb: t('plan.verb.forget'),
    run: change('POST', '/history/clear', { provider: r.provider, manga_id: r.manga_id })
  })
}
function clearAll() {
  plan.open({
    title: t('history.clear_title'),
    verb: t('plan.verb.clear'),
    run: change('POST', '/history/clear')
  })
}
</script>

<template>
  <div class="d-flex align-items-center mb-2">
    <span class="small text-secondary me-auto">{{
      data ? t('history.total', data.total) : ''
    }}</span>
    <button
      v-if="st.allows('POST /v1/history/clear')"
      class="opens btn btn-sm btn-outline-danger"
      :disabled="!data?.total"
      @click="clearAll"
    >
      {{ t('history.clear_all') }}
    </button>
  </div>
  <LoadState
    :loading="loading && !data"
    :error="error"
    :empty="data && !data.reads.length"
    :empty-text="t('history.none')"
  />
  <table v-if="data?.reads.length || table.filtering.value" class="table table-sm">
    <thead>
      <tr>
        <SortTh :t="table" col="manga">{{ t('history.col.manga') }}</SortTh
        ><SortTh :t="table" col="chapter">{{ t('history.col.chapter') }}</SortTh
        ><SortTh :t="table" col="provider" class="d-none d-md-table-cell">{{
          t('history.col.provider')
        }}</SortTh
        ><SortTh :t="table" col="times">{{ t('history.col.times') }}</SortTh
        ><SortTh :t="table" col="last" class="d-none d-md-table-cell">{{
          t('history.col.last')
        }}</SortTh>
        <th></th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow
        v-for="r in table.rows.value"
        :key="`${r.provider}${r.manga_id}${r.chapter}`"
        :to="mangaRoute(r.library_manga, r.provider, r.manga_id)"
        :label="r.manga_title"
      >
        <td>{{ r.manga_title }}</td>
        <td>
          {{ num(r.chapter) }} <span class="small text-secondary">{{ r.chapter_title }}</span>
        </td>
        <td class="d-none d-md-table-cell small"><ProviderName :id="r.provider" /></td>
        <td>{{ r.count }}</td>
        <td class="d-none d-md-table-cell small"><TimeText :at="r.last" /></td>
        <td class="text-end">
          <button
            v-if="st.allows('POST /v1/history/clear')"
            class="btn btn-sm btn-link text-danger py-0"
            :title="t('history.forget_tip')"
            @click="forget(r)"
          >
            <i class="bi bi-trash" />
          </button>
        </td>
      </GoToRow>
    </tbody>
  </table>
  <PagerNav v-if="data" v-model="offset" :total="data.total" :size="pageSize" />
</template>
