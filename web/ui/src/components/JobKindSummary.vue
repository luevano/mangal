<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { JobKind } from '@/api/schemas'
import JobProgress from '@/components/JobProgress.vue'
import TimeText from '@/components/TimeText.vue'
import { nextLabel } from '@/composables/jobKinds'
import { useJobs } from '@/stores/jobs'
import { useStatus } from '@/stores/status'
import { useI18n } from 'vue-i18n'
import CodeText from '@/components/CodeText.vue'

// a job kind in short (the Jobs card's and its own page's): what runs now, the last run,
// the next, its schedule and what's missing
const props = defineProps<{ kind: JobKind }>()
const jobs = useJobs()
const st = useStatus()
const { t } = useI18n()
// the running job as the events say it now
const live = computed(() =>
  props.kind.running
    ? (jobs.list.find((j) => j.id === props.kind.running!.id) ?? props.kind.running)
    : undefined
)
</script>

<template>
  <div v-if="live" class="mb-2" data-test="kind-running">
    <div>
      {{ live.message || live.title
      }}<span v-if="live.total"> · {{ live.done ?? 0 }}/{{ live.total }}</span>
    </div>
    <JobProgress v-if="live.total" class="mt-1" :done="live.done" :total="live.total" />
  </div>
  <div v-else-if="kind.busy" class="mb-2">{{ kind.busy }}</div>
  <dl class="row mb-0 kind-facts">
    <dt class="col-5 col-sm-4">{{ t('jobs.summary_card.last_run') }}</dt>
    <dd class="col-7 col-sm-8" data-test="kind-last">
      <template v-if="kind.last">
        <TimeText :at="kind.last.finished || kind.last.started" />
        <span class="text-secondary"
          >({{
            t(kind.last.all ? 'jobs.summary_card.all' : 'jobs.summary_card.missing_only')
          }})</span
        >
        <span v-if="kind.last.error" class="text-danger"> · {{ kind.last.error }}</span>
        <span v-else-if="kind.last.summary">
          ·
          <CodeText
            :code="kind.last.summary_code"
            :args="kind.last.summary_args"
            :english="kind.last.summary"
        /></span>
        <RouterLink
          v-if="kind.kind === 'check' && kind.last.run"
          class="btn btn-sm btn-outline-secondary py-0 ms-1"
          :to="{ name: 'run', params: { id: kind.last.run } }"
          data-test="kind-run"
          >{{ t('jobs.summary_card.run', { id: kind.last.run }) }}</RouterLink
        >
        <RouterLink
          v-else-if="
            (kind.kind === 'sources' || kind.kind === 'health') &&
            kind.last.run &&
            st.allows('GET /v1/health')
          "
          class="btn btn-sm btn-outline-secondary py-0 ms-1"
          :to="{ name: 'health' }"
          data-test="kind-findings"
          >{{ t('jobs.summary_card.findings') }}</RouterLink
        >
      </template>
      <span v-else class="text-secondary">{{ t('jobs.summary_card.never') }}</span>
    </dd>
    <dt class="col-5 col-sm-4">{{ t('jobs.summary_card.next_run') }}</dt>
    <dd class="col-7 col-sm-8" data-test="kind-next">
      <TimeText v-if="kind.next" :at="kind.next" />
      <template v-else>{{ nextLabel(kind) }}</template>
    </dd>
    <template v-if="kind.schedule">
      <dt class="col-5 col-sm-4">{{ t('jobs.summary_card.schedule') }}</dt>
      <dd class="col-7 col-sm-8">
        <code>{{ kind.schedule }}</code>
        <span class="text-secondary text-break ms-1">{{ kind.schedule_key }}</span>
      </dd>
    </template>
    <template v-if="kind.delay">
      <dt class="col-5 col-sm-4">{{ t('jobs.summary_card.delay') }}</dt>
      <dd class="col-7 col-sm-8">{{ kind.delay }}</dd>
    </template>
    <template v-if="kind.missing !== undefined">
      <dt class="col-5 col-sm-4">{{ t('jobs.kind.missing') }}</dt>
      <dd class="col-7 col-sm-8">
        <span class="fw-semibold" :class="{ 'text-warning-emphasis': kind.missing }">{{
          kind.missing
        }}</span>
        <span class="text-secondary ms-1">{{ kind.missing_what }}</span>
      </dd>
    </template>
  </dl>
</template>

<style scoped>
/* the facts as the Health widgets' rows: the label muted, its value beside it */
.kind-facts {
  row-gap: 0.15rem;
}
.kind-facts dt {
  font-weight: normal;
  color: var(--bs-secondary-color);
}
.kind-facts dd {
  margin-bottom: 0;
}
</style>
