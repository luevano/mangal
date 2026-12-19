<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useProviders } from '@/stores/providers'
import MangaLink from '@/components/MangaLink.vue'
import { computed, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Job } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import SortTh from '@/components/SortTh.vue'
import PagerNav from '@/components/PagerNav.vue'
import { usePager } from '@/composables/usePager'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useTable } from '@/composables/useTable'
import { num, size } from '@/composables/format'
import JobProgress from '@/components/JobProgress.vue'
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

crumbs(() => [{ title: 'Downloads' }])
const jobs = useJobs()
const action = useAction()
const st = useStatus()
onMounted(() => jobs.load())

const sorted = computed(() => [...jobs.list].sort((a, b) => b.id - a.id))
const pager = usePager(sorted, 50)
const recent = useLoad(() => ok(client.GET('/v1/library/downloads', { params: { query: { limit: 50 } } })), [() => jobs.finished])
const table = useTable(computed(() => recent.data.value?.downloads), {
  manga: { sort: (d) => d.manga_title },
  chapter: { sort: (d) => d.chapter },
  provider: { sort: (d) => d.provider, filter: (d) => d.provider, label: useProviders().name, provider: true },
  format: { sort: (d) => d.format, filter: (d) => d.format },
  size: { sort: (d) => d.size },
  when: { sort: (d) => d.downloaded }
}, '', false, '-when')

function cancel(j: Job) {
  action.run(() => ok(client.POST('/v1/jobs/{id}/cancel', { params: { path: { id: j.id } } })), 'Cancelling')
}
function retry(j: Job) {
  action.run(() => ok(client.POST('/v1/jobs/{id}/retry', { params: { path: { id: j.id } } })), (n) => `Queued again as ${n.id}`)
}
function remove(j: Job) {
  action.run(() => ok(client.DELETE('/v1/jobs/{id}', { params: { path: { id: j.id } } }))).then(() => jobs.load())
}
async function clearQueue() {
  if (!(await useConfirm().ask({ title: 'Clear the queue?', body: 'The queued jobs are removed before they run; the running ones go on.', verb: t('plan.verb.clear_the_queue'), danger: true }))) return
  action.run(() => ok(client.POST('/v1/jobs/clear', { body: {} })), (r) => `${r.count} removed from the queue`).then(() => jobs.load())
}
</script>

<template>
  <div class="d-flex align-items-center mb-2">
    <span class="me-auto small text-secondary">{{ jobs.running }} running · {{ jobs.queued }} queued</span>
    <RouterLink class="btn btn-sm btn-outline-secondary me-2" :to="{ name: 'jobs' }" data-test="to-jobs"><i class="bi bi-list-task me-1" />Jobs</RouterLink>
    <button v-if="st.allows('POST /v1/jobs/clear')" class="opens btn btn-sm btn-outline-danger" :disabled="!jobs.queued" @click="clearQueue">Clear the queue</button>
  </div>
  <LoadState :loading="!jobs.loaded" :error="jobs.error" :empty="jobs.loaded && !jobs.list.length" empty-text="No jobs (downloads and scans asked here or through the API show here)." />
  <div v-for="j in pager.items.value" :key="j.id" class="card mb-2" data-test="job">
    <div class="card-body py-2">
      <div class="d-flex flex-wrap gap-2 align-items-center">
        <JobStatusBadge :status="j.status" />
        <span class="small text-secondary">{{ j.kind }} #{{ j.id }}</span>
        <span class="fw-semibold me-auto">{{ j.title }}</span>
        <span v-if="j.total" class="small">{{ j.done ?? 0 }}/{{ j.total }}</span>
        <button v-if="!finishedStatuses.includes(j.status) && st.allows('POST /v1/jobs/{id}/cancel')" class="btn btn-sm btn-outline-danger py-0" @click="cancel(j)">Cancel</button>
        <button v-if="(j.status === 'failed' || j.status === 'cancelled') && st.allows('POST /v1/jobs/{id}/retry')" class="btn btn-sm btn-outline-primary py-0" @click="retry(j)">Retry</button>
        <button v-if="finishedStatuses.includes(j.status) && st.allows('DELETE /v1/jobs/{id}')" class="btn btn-sm btn-outline-secondary py-0" title="Remove from the list" @click="remove(j)"><i class="bi bi-trash" /></button>
      </div>
      <JobProgress v-if="activeStatuses.includes(j.status) && j.part" class="mt-2" :part="j.part" />
      <div class="small text-secondary mt-1">
        <span v-if="j.message">{{ j.message }}</span>
        <span v-if="j.note"> · {{ j.note }}</span>
        <span v-if="j.behind"> · behind {{ j.behind }}</span>
        <span v-if="j.error" class="text-danger"> · {{ j.error }}</span>
        <span> · added <TimeText :at="j.added" /></span>
      </div>
      <PlanRows v-if="j.results?.length" class="mt-1 mb-0" data-test="job-results">
        <PlanRow v-for="r in j.results" :key="r.chapter + r.title" :title="`Chapter ${num(r.chapter)}${r.title ? ` “${r.title}”` : ''}`">
          <template #badges>
            <span v-if="r.error" class="badge text-bg-danger">failed</span>
            <span v-else-if="r.skipped" class="badge text-bg-light border">skipped</span>
            <span v-else-if="r.unavailable" class="badge text-bg-warning">unavailable</span>
            <span v-else class="badge text-bg-success">downloaded</span>
          </template>
          <div v-if="r.error" class="text-danger">{{ r.error }}</div>
          <div v-else-if="r.skipped" class="text-secondary">{{ r.skipped }}</div>
          <div v-else-if="r.unavailable" class="text-warning">{{ r.unavailable }}</div>
        </PlanRow>
      </PlanRows>
    </div>
  </div>
  <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  <h6 class="mt-4">Downloaded lately</h6>
  <LoadState :loading="recent.loading.value && !recent.data.value" :error="recent.error.value" :empty="recent.data.value && !recent.data.value.downloads.length" empty-text="Nothing downloaded yet." />
  <table v-if="recent.data.value?.downloads.length" class="table table-sm">
    <thead><tr><SortTh :t="table" col="manga">Manga</SortTh><SortTh :t="table" col="chapter">Chapter</SortTh><SortTh :t="table" col="provider" class="d-none d-md-table-cell">Provider</SortTh><SortTh :t="table" col="format" class="d-none d-md-table-cell">Format</SortTh><SortTh :t="table" col="size" class="d-none d-md-table-cell">Size</SortTh><SortTh :t="table" col="when">When</SortTh></tr></thead>
    <tbody>
      <tr v-for="d in table.rows.value" :key="d.path">
        <td>
          <MangaLink :title="d.manga_title" :provider="d.provider" :manga-id="d.manga_id" />
        </td>
        <td>{{ num(d.chapter) }} <span class="small text-secondary">{{ d.chapter_title }}</span></td>
        <td class="d-none d-md-table-cell small"><ProviderName :id="d.provider" /></td>
        <td class="d-none d-md-table-cell small">{{ d.format }}</td>
        <td class="d-none d-md-table-cell small text-nowrap">{{ d.size ? size(d.size) : '' }}</td>
        <td class="small"><TimeText :at="d.downloaded" /></td>
      </tr>
    </tbody>
  </table>
</template>
