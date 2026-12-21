<script setup lang="ts">
import { computed } from 'vue'
import client, { ok } from '@/api/client'
import GoToCard from '@/components/GoToCard.vue'
import LoadState from '@/components/LoadState.vue'
import JobKindSummary from '@/components/JobKindSummary.vue'
import JobStatusBadge from '@/components/JobStatusBadge.vue'
import KindActions from '@/components/KindActions.vue'
import { useLoad } from '@/composables/useLoad'
import { kindIcon, kindState } from '@/composables/jobKinds'
import { crumbs } from '@/stores/crumbs'
import { useJobs, activeStatuses } from '@/stores/jobs'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
crumbs(() => [{ title: t('jobs.kind.jobs') }])
const jobs = useJobs()

const kinds = useLoad(
  () => ok(client.GET('/v1/jobs/kinds')),
  [() => jobs.finished, () => jobs.running, () => jobs.queued]
)
const downloads = computed(() => {
  const d = jobs.list.filter((j) => j.kind === 'download')
  return {
    running: d.filter((j) => activeStatuses.includes(j.status)).length,
    queued: d.filter((j) => j.status === 'queued').length
  }
})
</script>

<template>
  <p class="small text-secondary mb-2">{{ t('jobs.page.about') }}</p>
  <GoToCard
    class="mb-3"
    icon="bi-download"
    :title="t('jobs.page.downloads')"
    :to="{ name: 'downloads' }"
    data-test="downloads-card"
  >
    <template #side>{{
      t('jobs.page.downloads_counts', { running: downloads.running, queued: downloads.queued })
    }}</template>
  </GoToCard>
  <LoadState :loading="kinds.loading.value && !kinds.data.value" :error="kinds.error.value" />
  <div class="row row-cols-1 row-cols-lg-2 g-3">
    <div v-for="k in kinds.data.value ?? []" :key="k.kind" class="col">
      <GoToCard
        class="h-100"
        :icon="kindIcon(k.kind)"
        :title="k.title"
        :to="{ name: 'job-kind', params: { kind: k.kind } }"
        :data-test="`kind-${k.kind}`"
      >
        <template #side><JobStatusBadge :status="kindState(k)" /></template>
        <p class="text-secondary mb-2">{{ k.about }}</p>
        <JobKindSummary :kind="k" />
        <div class="d-flex flex-wrap gap-2 mt-2">
          <KindActions :kind="k" @changed="kinds.load()" />
        </div>
      </GoToCard>
    </div>
  </div>
</template>
