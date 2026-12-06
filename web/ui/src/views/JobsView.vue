<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import client, { ok } from '@/api/client'
import LoadState from '@/components/LoadState.vue'
import JobKindSummary from '@/components/JobKindSummary.vue'
import JobStatusBadge from '@/components/JobStatusBadge.vue'
import KindActions from '@/components/KindActions.vue'
import { useLoad } from '@/composables/useLoad'
import { kindState } from '@/composables/jobKinds'
import { crumbs } from '@/stores/crumbs'
import { useJobs, activeStatuses } from '@/stores/jobs'

crumbs(() => [{ title: 'Jobs' }])
const jobs = useJobs()

const kinds = useLoad(() => ok(client.GET('/v1/jobs/kinds')), [() => jobs.finished, () => jobs.running, () => jobs.queued])
const downloads = computed(() => {
  const d = jobs.list.filter((j) => j.kind === 'download')
  return { running: d.filter((j) => activeStatuses.includes(j.status)).length, queued: d.filter((j) => j.status === 'queued').length }
})
</script>

<template>
  <p class="small text-secondary mb-2">The maintenance jobs; mangal serve runs their schedules.</p>
  <RouterLink :to="{ name: 'downloads' }" class="card mb-3 text-decoration-none" data-test="downloads-card">
    <div class="card-body py-2 d-flex align-items-center gap-2">
      <i class="bi bi-download" />
      <span class="fw-semibold">Downloads:</span>
      <span>{{ downloads.running }} running, {{ downloads.queued }} queued</span>
      <i class="bi bi-arrow-right ms-auto" />
    </div>
  </RouterLink>
  <LoadState :loading="kinds.loading.value && !kinds.data.value" :error="kinds.error.value" />
  <div class="row row-cols-1 row-cols-lg-2 g-3">
    <div v-for="k in kinds.data.value ?? []" :key="k.kind" class="col">
      <div class="card h-100" :data-test="`kind-${k.kind}`">
        <div class="card-header d-flex align-items-center gap-2">
          <span class="fw-semibold me-auto">{{ k.title }}</span>
          <JobStatusBadge :status="kindState(k)" />
        </div>
        <div class="card-body small">
          <p class="text-secondary mb-2">{{ k.about }}</p>
          <JobKindSummary :kind="k" />
        </div>
        <div class="card-footer d-flex flex-wrap gap-2">
          <KindActions :kind="k" @changed="kinds.load()" />
          <RouterLink class="btn btn-sm btn-link ms-auto" :to="{ name: 'job-kind', params: { kind: k.kind } }">Details</RouterLink>
        </div>
      </div>
    </div>
  </div>
</template>
