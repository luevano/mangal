<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useJobs, activeStatuses } from '@/stores/jobs'
import JobProgress from '@/components/JobProgress.vue'
import { useI18n } from 'vue-i18n'

const jobs = useJobs()
const { t } = useI18n()
const current = computed(() => jobs.list.find((j) => activeStatuses.includes(j.status)))
</script>

<template>
  <Transition name="jobbar">
    <RouterLink
      v-if="jobs.running || jobs.queued"
      :to="{ name: 'downloads' }"
      class="jobbar d-flex align-items-center gap-2 px-3 py-1 small text-decoration-none text-body"
      data-test="jobbar"
    >
      <span class="spinner-grow spinner-grow-sm text-info" />
      <span class="text-nowrap">{{
        t('jobs.bar.counts', { running: jobs.running, queued: jobs.queued })
      }}</span>
      <span v-if="current" class="text-secondary text-truncate"
        >— {{ current.title }}{{ current.message ? ': ' + current.message : ''
        }}{{ current.note ? ' · ' + current.note : '' }}</span
      >
      <JobProgress v-if="current?.part" class="flex-grow-1 jobbar-progress" :part="current.part" />
    </RouterLink>
  </Transition>
</template>

<style scoped>
.jobbar {
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  height: var(--jobbar-h);
  background: var(--bs-tertiary-bg);
  border-top: 1px solid var(--bs-border-color);
  /* over the selection bar, that slides out from behind it */
  z-index: 1031;
  transition: transform var(--bar-slide);
}
.jobbar-enter-from,
.jobbar-leave-to {
  transform: translateY(100%);
}
.jobbar-progress {
  height: 4px;
  max-width: 200px;
}
</style>
