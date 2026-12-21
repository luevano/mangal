<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import client, { ok } from '@/api/client'
import type { JobProvider } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import SectionHead from '@/components/SectionHead.vue'
import JobKindSummary from '@/components/JobKindSummary.vue'
import JobStatusBadge from '@/components/JobStatusBadge.vue'
import KindActions from '@/components/KindActions.vue'
import TimeText from '@/components/TimeText.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import ProviderName from '@/components/ProviderName.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { kindState, kindIcon } from '@/composables/jobKinds'
import { crumbs } from '@/stores/crumbs'
import { useJobs, finishedStatuses } from '@/stores/jobs'
import { useStatus } from '@/stores/status'
import { useI18n } from 'vue-i18n'

const route = useRoute()
const { t } = useI18n()
const kind = computed(() => String(route.params.kind))
const jobs = useJobs()
const st = useStatus()
const action = useAction()
// an admin's
const admin = computed(() => st.allows('PUT /v1/jobs/kinds/{kind}/settings'))

const k = useLoad(
  () => ok(client.GET('/v1/jobs/kinds/{kind}', { params: { path: { kind: kind.value } } })),
  [kind, () => jobs.finished, () => jobs.running]
)
crumbs(() => [
  { title: t('jobs.kind.jobs'), to: { name: 'jobs' } },
  { title: k.data.value?.title ?? kind.value }
])
// its jobs here, the newest first
const recent = computed(() =>
  jobs.list.filter((j) => j.kind === kind.value).sort((a, b) => b.id - a.id)
)
const items = computed(() =>
  t(
    (
      {
        check: 'jobs.kind.items_watches',
        sources: 'jobs.kind.items_sources',
        urls: 'jobs.kind.items_sources'
      } as Record<string, string>
    )[kind.value] ?? 'jobs.kind.items'
  )
)

// toggle turns the provider on or off for the kind (an admin's)
function toggle(p: JobProvider) {
  action
    .run(
      () =>
        ok(
          client.PUT('/v1/jobs/kinds/{kind}/settings', {
            params: { path: { kind: kind.value } },
            body: { providers: { [p.provider]: p.on ? 'off' : 'on' } }
          })
        ),
      t(p.on ? 'jobs.kind.turned_off' : 'jobs.kind.turned_on', { name: p.name })
    )
    .then(() => k.load())
}
</script>

<template>
  <LoadState :loading="k.loading.value && !k.data.value" :error="k.error.value" />
  <template v-if="k.data.value">
    <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
      <h4 class="me-auto mb-0">
        <i class="bi me-1 text-secondary" :class="kindIcon(k.data.value.kind)" />{{
          k.data.value.title
        }}
        <JobStatusBadge class="fs-6" :status="kindState(k.data.value)" />
      </h4>
      <KindActions :kind="k.data.value" @changed="k.load()" />
    </div>
    <p class="text-secondary">{{ k.data.value.about }}</p>
    <div class="small mb-3"><JobKindSummary :kind="k.data.value" /></div>
    <div v-if="kind === 'check'" class="d-flex gap-2 mb-3" data-test="kind-pages">
      <RouterLink
        class="btn btn-sm btn-outline-secondary"
        :to="{ name: 'watches' }"
        :title="t('jobs.kind.watches_title')"
        ><i class="bi bi-eye me-1" />{{ t('jobs.runs.watches') }}</RouterLink
      >
      <RouterLink
        class="btn btn-sm btn-outline-secondary"
        :to="{ name: 'runs' }"
        :title="t('jobs.kind.runs_title')"
        ><i class="bi bi-list-check me-1" />{{ t('jobs.runs.title') }}</RouterLink
      >
    </div>
    <div
      v-else-if="(kind === 'sources' || kind === 'health') && st.allows('GET /v1/health')"
      class="mb-3"
      data-test="kind-pages"
    >
      <RouterLink
        class="btn btn-sm btn-outline-secondary"
        :to="{ name: 'health' }"
        :title="t('jobs.kind.health_title')"
        ><i class="bi bi-heart-pulse me-1" />{{ t('health.page.title') }}</RouterLink
      >
    </div>
    <div class="phone-x-scroll">
      <table
        v-if="k.data.value.providers?.length"
        class="table table-sm small"
        data-test="kind-providers"
      >
        <thead>
          <tr>
            <th>{{ t('common.provider') }}</th>
            <th>{{ t('jobs.kind.on') }}</th>
            <th>{{ t('jobs.kind.interval') }}</th>
            <th v-if="!k.data.value.manual" class="text-end">{{ items }}</th>
            <th v-if="!k.data.value.manual" class="text-end">{{ t('jobs.kind.missing') }}</th>
            <th v-if="!k.data.value.manual" class="d-none d-md-table-cell">
              {{ t('jobs.kind.next') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="p in k.data.value.providers"
            :key="p.provider"
            :class="{ 'text-secondary': !p.on }"
          >
            <td><ProviderName :id="p.provider" /></td>
            <td>
              <div class="form-check form-switch mb-0">
                <input
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :checked="p.on"
                  :disabled="!admin"
                  :aria-label="t('jobs.kind.provider_on', { name: p.name })"
                  @change="toggle(p)"
                />
              </div>
              <span v-if="p.default" class="text-secondary">{{
                t('jobs.kind.default', { value: p.default })
              }}</span>
            </td>
            <td>{{ p.interval || '-' }}</td>
            <td v-if="!k.data.value.manual" class="text-end">{{ p.items }}</td>
            <td v-if="!k.data.value.manual" class="text-end">{{ p.missing }}</td>
            <td v-if="!k.data.value.manual" class="d-none d-md-table-cell">
              <TimeText :at="p.next" mode="date" none="-" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <SectionHead v-if="recent.length" icon="bi-list-task" :title="t('jobs.kind.its_jobs')" />
    <PlanRows v-if="recent.length" data-test="kind-jobs">
      <PlanRow
        v-for="j in recent"
        :key="j.id"
        :class="{ 'list-group-item-primary': String(j.id) === String(route.query.job) }"
      >
        <template #title
          ><span class="text-secondary">#{{ j.id }}</span> {{ j.title }}</template
        >
        <template #badges>
          <span
            v-if="finishedStatuses.includes(j.status) && j.finished"
            class="small text-secondary"
            ><TimeText :at="j.finished"
          /></span>
          <JobStatusBadge :status="j.status" />
        </template>
        <div v-if="j.message" class="text-secondary">{{ j.message }}</div>
        <div v-if="j.error" class="text-danger">{{ j.error }}</div>
      </PlanRow>
    </PlanRows>
  </template>
</template>
