<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Job } from '@/api/schemas'

// a job's progress bar, from its part (0..1) or done of total; with a download's results, its
// chapters by how they went (downloaded, already there, unavailable, failed), the one going
// (its part) and the ones left, like the storage bar's pieces; legend: their counts under it
const props = defineProps<{
  part?: number
  done?: number
  total?: number
  results?: Job['results']
  legend?: boolean
}>()
const { t } = useI18n()
const pct = computed(() =>
  Math.round((props.part ?? (props.total ? (props.done ?? 0) / props.total : 0)) * 100)
)

type Outcome = 'downloaded' | 'existing' | 'unavailable' | 'failed' | 'todo'
const ORDER: Outcome[] = ['downloaded', 'existing', 'unavailable', 'failed', 'todo']
const counts = computed(() => {
  const c: Record<Outcome, number> = {
    downloaded: 0,
    existing: 0,
    unavailable: 0,
    failed: 0,
    todo: 0
  }
  for (const r of props.results ?? []) {
    if (r.error) c.failed++
    else if (r.unavailable) c.unavailable++
    else if (r.skipped) c.existing++
    else if (r.path) c.downloaded++
    else c.todo++
  }
  return c
})
const n = computed(() => props.results?.length ?? 0)
// the chapter going now: the first left, filled by its part
const going = computed(() => (counts.value.todo && props.part ? props.part : 0))
const pieces = computed(() =>
  ORDER.filter((o) => counts.value[o]).map((o) => ({
    o,
    grow: o === 'todo' ? counts.value.todo - going.value : counts.value[o],
    label: t(`downloads.progress.${o}`, { n: counts.value[o] })
  }))
)
</script>

<template>
  <div v-if="n">
    <div
      class="job-parts"
      role="progressbar"
      :aria-valuenow="Math.round(((n - counts.todo) / n) * 100)"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuetext="pieces.map((p) => p.label).join(', ')"
      data-test="job-parts"
    >
      <template v-for="p in pieces" :key="p.o">
        <span
          v-if="p.o === 'todo' && going"
          class="job-part job-going"
          :style="{ flexGrow: going }"
          :title="t('downloads.progress.going', { n: Math.round(going * 100) })"
        />
        <span
          class="job-part"
          :class="`job-${p.o}`"
          :style="{ flexGrow: p.grow }"
          :title="p.label"
        />
      </template>
    </div>
    <div v-if="legend" class="job-legend small text-secondary" data-test="job-legend">
      <span v-for="p in pieces" :key="p.o"
        ><span class="job-dot" :class="`job-${p.o}`" />{{ p.label }}</span
      >
    </div>
  </div>
  <div
    v-else
    class="progress progress-thin"
    role="progressbar"
    :aria-valuenow="pct"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div class="progress-bar" :style="{ width: `${pct}%` }" />
  </div>
</template>

<style scoped>
.job-parts {
  display: flex;
  gap: 2px;
  height: 6px;
  border-radius: 3px;
  overflow: hidden;
  background: var(--mg-meter-track);
}
.job-part {
  flex-basis: 0;
  min-width: 2px;
  transition: flex-grow 0.3s ease-out;
}
.job-downloaded {
  background: var(--bs-success);
}
.job-existing {
  background: color-mix(in srgb, var(--bs-secondary-color) 45%, transparent);
}
.job-unavailable {
  background: var(--bs-warning);
}
.job-failed {
  background: var(--bs-danger);
}
.job-going {
  background: var(--bs-primary);
}
.job-todo {
  background: transparent;
}
.job-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0.1rem 0.75rem;
  margin-top: 0.2rem;
}
.job-dot {
  display: inline-block;
  width: 0.55rem;
  height: 0.55rem;
  margin-right: 0.3rem;
  border-radius: 50%;
}
.job-dot.job-todo {
  border: 1px solid var(--bs-border-color);
}
@media (prefers-reduced-motion: reduce) {
  .job-part {
    transition: none;
  }
}
</style>
