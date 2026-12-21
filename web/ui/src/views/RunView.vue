<script setup lang="ts">
import TextChips from '@/components/TextChips.vue'
import { useProviders } from '@/stores/providers'
import TimeText from '@/components/TimeText.vue'
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import client, { ok } from '@/api/client'
import LiveLog from '@/components/LiveLog.vue'
import LoadState from '@/components/LoadState.vue'
import GoToRow from '@/components/GoToRow.vue'
import SectionHead from '@/components/SectionHead.vue'
import SortTh from '@/components/SortTh.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { num } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useWatches } from '@/stores/watches'
import ProviderName from '@/components/ProviderName.vue'
import { useI18n } from 'vue-i18n'
import { runKind } from '@/composables/jobs'

const route = useRoute()
const { t, te } = useI18n()
// a watch's status in this run (new, none, error, skipped)
const status = (s: string) => (te(`jobs.run.status.${s}`) ? t(`jobs.run.status.${s}`) : s)
const id = computed(() => Number(route.params.id))
const watches = useWatches()
const action = useAction()
const st = useStatus()
const run = useLoad(
  () => ok(client.GET('/v1/runs/{id}', { params: { path: { id: id.value } } })),
  [id, () => watches.runsVersion]
)
crumbs(() => [
  { title: t('jobs.runs.watches'), to: { name: 'watches' } },
  { title: t('jobs.runs.title'), to: { name: 'runs' } },
  { title: `#${id.value}` }
])
const live = computed(() => watches.live.filter((e) => e.run === id.value))
const table = useTable(
  computed(() => run.data.value?.results),
  {
    watch: { sort: (r) => r.title },
    provider: {
      sort: (r) => r.provider,
      filter: (r) => r.provider,
      label: useProviders().name,
      provider: true
    },
    status: { sort: (r) => r.status, filter: (r) => r.status },
    chapters: { sort: (r) => r.chapters?.length ?? 0 }
  }
)
const pager = usePager(table.rows, 100)

function cancel() {
  action.run(
    () => ok(client.POST('/v1/runs/{id}/cancel', { params: { path: { id: id.value } } })),
    t('jobs.run.cancelling')
  )
}
</script>

<template>
  <LoadState :loading="run.loading.value && !run.data.value" :error="run.error.value" />
  <template v-if="run.data.value">
    <div class="d-flex align-items-center mb-2">
      <h4 class="me-auto mb-0">
        {{ t('jobs.run.title', { id: run.data.value.id }) }}
        <small class="text-secondary fs-6">{{ runKind(run.data.value.kind) }}</small>
      </h4>
      <button
        v-if="!run.data.value.finished && st.allows('POST /v1/runs/{id}/cancel')"
        class="btn btn-sm btn-outline-danger"
        @click="cancel"
      >
        {{ t('common.cancel') }}
      </button>
    </div>
    <p class="small text-secondary">
      <TimeText :at="run.data.value.started" mode="date" /> →
      <TimeText :at="run.data.value.finished" mode="date" :none="t('jobs.runs.running')" /> ·
      {{
        t('jobs.run.counts', {
          watches: run.data.value.watches,
          new: run.data.value.new_chapters,
          errors: run.data.value.errors
        })
      }}
    </p>
    <table v-if="run.data.value.results?.length" class="table table-sm">
      <thead>
        <tr>
          <SortTh :t="table" col="watch">{{ t('jobs.run.watch') }}</SortTh
          ><SortTh :t="table" col="provider">{{ t('common.provider') }}</SortTh
          ><SortTh :t="table" col="status">{{ t('jobs.run.status_col') }}</SortTh
          ><SortTh :t="table" col="chapters">{{ t('jobs.run.chapters') }}</SortTh>
          <th></th>
        </tr>
      </thead>
      <tbody>
        <GoToRow
          v-for="r in pager.items.value"
          :key="r.id"
          :to="r.watch ? { name: 'watch', params: { id: r.watch } } : undefined"
          :label="r.title"
        >
          <td>{{ r.title }}</td>
          <td class="small"><ProviderName :id="r.provider" /></td>
          <td :class="{ 'text-danger': r.status === 'error', 'text-success': r.status === 'new' }">
            {{ status(r.status) }}<span v-if="r.error" class="small"> · {{ r.error }}</span>
          </td>
          <td class="small">
            <TextChips :items="(r.chapters ?? []).map((c) => num(c.number))" />
            <span v-if="r.skipped?.length" class="text-secondary ms-1"
              >{{ t('jobs.run.skipped_label') }}
              <TextChips muted :items="r.skipped.map((n) => num(n))"
            /></span>
          </td>
        </GoToRow>
      </tbody>
    </table>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
    <template v-if="!run.data.value.finished">
      <SectionHead icon="bi-broadcast" :title="t('jobs.run.live')" />
      <LiveLog :events="live" />
    </template>
  </template>
</template>
