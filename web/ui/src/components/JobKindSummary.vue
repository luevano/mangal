<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { JobKind } from '@/api/schemas'
import JobProgress from '@/components/JobProgress.vue'
import TimeText from '@/components/TimeText.vue'
import { nextLabel } from '@/composables/jobKinds'
import { useJobs } from '@/stores/jobs'
import { useStatus } from '@/stores/status'

// a job kind in short (the Jobs card's and its own page's): what runs now, the last run,
// the next, its schedule and what's missing
const props = defineProps<{ kind: JobKind }>()
const jobs = useJobs()
const st = useStatus()
// the running job as the events say it now
const live = computed(() => (props.kind.running ? (jobs.list.find((j) => j.id === props.kind.running!.id) ?? props.kind.running) : undefined))
</script>

<template>
  <div v-if="live" class="mb-2" data-test="kind-running">
    <div>{{ live.message || live.title }}<span v-if="live.total"> · {{ live.done ?? 0 }}/{{ live.total }}</span></div>
    <JobProgress v-if="live.total" class="mt-1" :done="live.done" :total="live.total" />
  </div>
  <div v-else-if="kind.busy" class="mb-2">{{ kind.busy }}</div>
  <dl class="row mb-0">
    <dt class="col-4">Last run</dt>
    <dd class="col-8" data-test="kind-last">
      <template v-if="kind.last">
        <TimeText :at="kind.last.finished || kind.last.started" /> <span class="text-secondary">({{ kind.last.all ? 'all' : 'missing' }})</span>
        <span v-if="kind.last.error" class="text-danger"> · {{ kind.last.error }}</span>
        <span v-else-if="kind.last.summary"> · {{ kind.last.summary }}</span>
        <RouterLink v-if="kind.kind === 'check' && kind.last.run" class="btn btn-sm btn-outline-secondary py-0 ms-1" :to="{ name: 'run', params: { id: kind.last.run } }" data-test="kind-run">Run {{ kind.last.run }}</RouterLink>
        <RouterLink v-else-if="(kind.kind === 'sources' || kind.kind === 'health') && kind.last.run && st.allows('GET /v1/health')" class="btn btn-sm btn-outline-secondary py-0 ms-1" :to="{ name: 'health' }" data-test="kind-findings">Findings</RouterLink>
      </template>
      <span v-else class="text-secondary">never</span>
    </dd>
    <dt class="col-4">Next run</dt>
    <dd class="col-8" data-test="kind-next">{{ nextLabel(kind) }}</dd>
    <template v-if="kind.schedule">
      <dt class="col-4">Schedule</dt>
      <dd class="col-8"><code>{{ kind.schedule }}</code> <span class="text-secondary">{{ kind.schedule_key }}</span></dd>
    </template>
    <template v-if="kind.delay">
      <dt class="col-4">Pause between requests</dt>
      <dd class="col-8">{{ kind.delay }}</dd>
    </template>
    <template v-if="kind.missing !== undefined">
      <dt class="col-4">Missing</dt>
      <dd class="col-8">{{ kind.missing }} <span class="text-secondary">{{ kind.missing_what }}</span></dd>
    </template>
  </dl>
</template>
