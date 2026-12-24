<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useProviders } from '@/stores/providers'
import GoToRow from '@/components/GoToRow.vue'
import { mangaRoute } from '@/composables/mangaRoute'
import { computed, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Job } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import SectionHead from '@/components/SectionHead.vue'
import SortTh from '@/components/SortTh.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { num, size } from '@/composables/format'
import JobProgress from '@/components/JobProgress.vue'
import { kindIcon } from '@/composables/jobKinds'
import JobStatusBadge from '@/components/JobStatusBadge.vue'
import TimeText from '@/components/TimeText.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useJobs, activeStatuses, finishedStatuses } from '@/stores/jobs'
import ProviderName from '@/components/ProviderName.vue'
import { useConfirm } from '@/stores/confirm'

const { t } = useI18n()

crumbs(() => [{ title: t('downloads.title') }])
const jobs = useJobs()
const action = useAction()
const st = useStatus()
onMounted(() => jobs.load())

const sorted = computed(() => [...jobs.list].sort((a, b) => b.id - a.id))
const pager = usePager(sorted, 50)
const recent = useLoad(
  () => ok(client.GET('/v1/library/downloads', { params: { query: { limit: 50 } } })),
  [() => jobs.finished]
)
const table = useTable(
  computed(() => recent.data.value?.downloads),
  {
    manga: { sort: (d) => d.manga_title },
    chapter: { sort: (d) => d.chapter },
    provider: {
      sort: (d) => d.provider,
      filter: (d) => d.provider,
      label: useProviders().name,
      provider: true
    },
    format: { sort: (d) => d.format, filter: (d) => d.format },
    size: { sort: (d) => d.size },
    when: { sort: (d) => d.downloaded }
  },
  '',
  false,
  '-when'
)

function cancel(j: Job) {
  action.run(
    () => ok(client.POST('/v1/jobs/{id}/cancel', { params: { path: { id: j.id } } })),
    t('downloads.cancelling')
  )
}
function retry(j: Job) {
  action.run(
    () => ok(client.POST('/v1/jobs/{id}/retry', { params: { path: { id: j.id } } })),
    (n) => t('downloads.queued_again', { job: n.id })
  )
}
async function remove(j: Job) {
  if (
    !(await useConfirm().ask({
      title: t('downloads.remove_title', { title: j.title }),
      body: t('downloads.remove_body'),
      verb: t('plan.verb.remove'),
      danger: true
    }))
  )
    return
  await action.run(() => ok(client.DELETE('/v1/jobs/{id}', { params: { path: { id: j.id } } })))
  jobs.load()
}
async function clearQueue() {
  if (
    !(await useConfirm().ask({
      title: t('downloads.clear.title'),
      body: t('downloads.clear.body'),
      verb: t('plan.verb.clear_the_queue'),
      danger: true
    }))
  )
    return
  action
    .run(
      () => ok(client.POST('/v1/jobs/clear', { body: {} })),
      (r) => t('downloads.clear.done', { n: r.count })
    )
    .then(() => jobs.load())
}
</script>

<template>
  <div class="d-flex align-items-center mb-2">
    <span class="me-auto small text-secondary">{{
      t('downloads.counts', { running: jobs.running, queued: jobs.queued })
    }}</span>
    <RouterLink
      class="btn btn-sm btn-outline-secondary me-2"
      :to="{ name: 'jobs' }"
      data-test="to-jobs"
      ><i class="bi bi-list-task me-1" />{{ t('downloads.jobs') }}</RouterLink
    >
    <button
      v-if="st.allows('POST /v1/jobs/clear')"
      class="opens btn btn-sm btn-outline-danger"
      :disabled="!jobs.queued"
      @click="clearQueue"
    >
      {{ t('downloads.clear_queue') }}
    </button>
  </div>
  <LoadState
    :loading="!jobs.loaded"
    :error="jobs.error"
    :empty="jobs.loaded && !jobs.list.length"
    :empty-text="t('downloads.none')"
  />
  <div v-for="j in pager.items.value" :key="j.id" class="card mb-2" data-test="job">
    <div class="card-body py-2">
      <div class="d-flex flex-wrap gap-2 align-items-center">
        <JobStatusBadge :status="j.status" />
        <span class="small text-secondary"
          ><i class="bi me-1" :class="kindIcon(j.kind)" />{{ j.kind }} #{{ j.id }}</span
        >
        <span class="fw-semibold me-auto">{{ j.title }}</span>
        <span v-if="j.total" class="small">{{ j.done ?? 0 }}/{{ j.total }}</span>
        <button
          v-if="!finishedStatuses.includes(j.status) && st.allows('POST /v1/jobs/{id}/cancel')"
          class="btn btn-sm btn-outline-danger py-0"
          @click="cancel(j)"
        >
          {{ t('downloads.cancel') }}
        </button>
        <button
          v-if="
            (j.status === 'failed' || j.status === 'cancelled') &&
            st.allows('POST /v1/jobs/{id}/retry')
          "
          class="btn btn-sm btn-outline-primary py-0"
          @click="retry(j)"
        >
          {{ t('downloads.retry') }}
        </button>
        <button
          v-if="finishedStatuses.includes(j.status) && st.allows('DELETE /v1/jobs/{id}')"
          class="btn btn-sm btn-outline-secondary py-0"
          :title="t('downloads.remove_tip')"
          @click="remove(j)"
        >
          <i class="bi bi-trash" />
        </button>
      </div>
      <JobProgress
        v-if="j.results?.length || (activeStatuses.includes(j.status) && j.part)"
        class="mt-2"
        :part="activeStatuses.includes(j.status) ? j.part : undefined"
        :results="j.results"
        legend
      />
      <div class="small text-secondary mt-1">
        <span v-if="j.message">{{ j.message }}</span>
        <span v-if="j.note"> · {{ j.note }}</span>
        <span v-if="j.behind"> · {{ t('downloads.behind', { n: j.behind }) }}</span>
        <span v-if="j.error" class="text-danger"> · {{ j.error }}</span>
        <span> · {{ t('downloads.added') }} <TimeText :at="j.added" /></span>
      </div>
      <PlanRows v-if="j.results?.length" class="mt-1 mb-0" data-test="job-results">
        <PlanRow
          v-for="r in j.results"
          :key="r.chapter + r.title"
          :title="
            r.title
              ? t('downloads.chapter_titled', { chapter: num(r.chapter), title: r.title })
              : t('downloads.chapter', { chapter: num(r.chapter) })
          "
        >
          <template #badges>
            <span v-if="r.error" class="badge text-bg-danger">{{ t('downloads.failed') }}</span>
            <span v-else-if="r.skipped" class="badge text-bg-light border">{{
              t('downloads.skipped')
            }}</span>
            <span v-else-if="r.unavailable" class="badge text-bg-warning">{{
              t('downloads.unavailable')
            }}</span>
            <span v-else class="badge text-bg-success">{{ t('downloads.downloaded') }}</span>
          </template>
          <div v-if="r.error" class="text-danger">{{ r.error }}</div>
          <div v-else-if="r.skipped" class="text-secondary">{{ r.skipped }}</div>
          <div v-else-if="r.unavailable" class="text-warning">{{ r.unavailable }}</div>
        </PlanRow>
      </PlanRows>
    </div>
  </div>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  <SectionHead icon="bi-clock-history" :title="t('downloads.lately')" />
  <LoadState
    :loading="recent.loading.value && !recent.data.value"
    :error="recent.error.value"
    :empty="recent.data.value && !recent.data.value.downloads.length"
    :empty-text="t('downloads.none_lately')"
  />
  <table v-if="recent.data.value?.downloads.length" class="table table-sm">
    <thead>
      <tr>
        <SortTh :t="table" col="manga">{{ t('downloads.column.manga') }}</SortTh
        ><SortTh :t="table" col="chapter">{{ t('downloads.column.chapter') }}</SortTh
        ><SortTh :t="table" col="provider" class="d-none d-md-table-cell">{{
          t('common.provider')
        }}</SortTh
        ><SortTh :t="table" col="format" class="d-none d-md-table-cell">{{
          t('downloads.column.format')
        }}</SortTh
        ><SortTh :t="table" col="size" class="d-none d-md-table-cell">{{
          t('downloads.column.size')
        }}</SortTh
        ><SortTh :t="table" col="when">{{ t('downloads.column.when') }}</SortTh>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <GoToRow
        v-for="d in table.rows.value"
        :key="d.path"
        :to="mangaRoute(d.library_manga, d.provider, d.manga_id)"
        :label="d.manga_title"
      >
        <td>{{ d.manga_title }}</td>
        <td>
          {{ num(d.chapter) }} <span class="small text-secondary">{{ d.chapter_title }}</span>
        </td>
        <td class="d-none d-md-table-cell small"><ProviderName :id="d.provider" /></td>
        <td class="d-none d-md-table-cell small">{{ d.format }}</td>
        <td class="d-none d-md-table-cell small text-nowrap">{{ d.size ? size(d.size) : '' }}</td>
        <td class="small"><TimeText :at="d.downloaded" /></td>
      </GoToRow>
    </tbody>
  </table>
</template>
