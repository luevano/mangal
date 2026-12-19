<script setup lang="ts">
import { computed } from 'vue'
import type { HealthReport, HealthStatus } from '@/api/schemas'
import GoToCard from '@/components/GoToCard.vue'
import LoadState from '@/components/LoadState.vue'
import ProviderName from '@/components/ProviderName.vue'
import TimeText from '@/components/TimeText.vue'
import { plural, size } from '@/composables/format'
import { matchLevel, type MatchLevel } from '@/composables/match'
import { useMetadataSources } from '@/composables/metadataSources'
import { useStatus } from '@/stores/status'

// HealthWidgets is the health page's second column: how the server is doing, a card per
// domain, compact (its numbers on the title's line), the card itself going to the page that
// owns its data (GoToCard, only with that page's permission). What warns is a finding in the
// main column too (A4-A8, W17).
const props = defineProps<{
  status?: HealthStatus
  loading: boolean
  error: string
  report?: HealthReport
}>()
const st = useStatus()
const sources = useMetadataSources()

const s = computed(() => props.status)
const used = (d: { total: number; free: number }) =>
  d.total > 0 ? Math.round(((d.total - d.free) * 100) / d.total) : 0
const cap = (w: string) => w.charAt(0).toUpperCase() + w.slice(1)
const uses = (list: string[]) => cap(list.join(', '))

// the library's size over the recorded days, a line scaled to its own range
const spark = computed(() => {
  const days = s.value?.days ?? []
  if (days.length < 2) return undefined
  const values = days.map((d) => d.library)
  const lo = Math.min(...values)
  const hi = Math.max(...values)
  const w = 100
  const h = 28
  const pts = values.map((v, i) => ({
    x: (i * w) / (values.length - 1),
    y: hi === lo ? h / 2 : h - 2 - ((v - lo) * (h - 4)) / (hi - lo),
    tip: `${days[i]!.day}: ${size(values[i])}`
  }))
  return { w, h, pts, line: pts.map((p) => `${p.x.toFixed(2)},${p.y.toFixed(2)}`).join(' ') }
})

function growth(n?: number) {
  if (n === undefined || n === null) return ''
  return (n < 0 ? '−' : '+') + size(Math.abs(n))
}

// the automatic matches to approve by the bands the badges colour them in
const bands = computed(() => {
  const cutoff = sources.value[0]?.match_score ?? 0.85
  const out: Record<MatchLevel, number> = { good: 0, fair: 0, low: 0, bad: 0 }
  for (const [score, n] of Object.entries(s.value?.library.unapproved ?? {}))
    out[matchLevel(Number(score) / 100, cutoff)] += n
  return (['bad', 'low', 'fair', 'good'] as MatchLevel[])
    .filter((b) => out[b])
    .map((b) => ({ band: b, n: out[b] }))
})
const bandNames: Record<MatchLevel, string> = {
  good: 'good',
  fair: 'fair',
  low: 'low',
  bad: 'under the cutoff'
}

// the folders whose .libmangal.json is missing (L2) or broken (M4), from the report
const markers = computed(() =>
  (props.report?.findings ?? [])
    .filter((f) => f.check === 'L2' || f.check === 'M4')
    .reduce((n, f) => n + (f.items?.length || 1), 0)
)

function took(r?: { started: string; finished?: string }) {
  if (!r?.finished) return ''
  const sec = Math.round((new Date(r.finished).getTime() - new Date(r.started).getTime()) / 1000)
  return sec < 60
    ? `${sec}s`
    : sec < 3600
      ? `${Math.round(sec / 60)} min`
      : `${(sec / 3600).toFixed(1)} h`
}

const errorRate = (c: { checks: number; errors: number }) =>
  c.checks ? Math.round((c.errors * 100) / c.checks) : 0
const providers = computed(() => (s.value?.providers ?? []).filter((p) => p.week.checks))
// the storage's folders, each to its page when there's one the user may open
const folders = computed(() => {
  const v = s.value
  if (!v) return []
  const ops = st.allows('GET /v1/ops') ? { name: 'ops' } : undefined
  return [
    { name: 'Logs', f: v.logs, to: st.allows('GET /v1/logs/files') ? { name: 'logs' } : undefined, test: 'logs', count: plural(v.logs.count, 'file'), none: 'none' },
    { name: 'Covers', f: v.covers, test: 'covers', none: 'none' },
    { name: 'Trash', f: v.trash, to: st.allows('GET /v1/library/trash') ? { name: 'trash' } : undefined, test: 'trash', none: 'empty', noCount: true },
    { name: 'Undo snapshots', f: v.snapshots, to: ops, test: 'snapshots', none: 'none' },
    { name: 'Backups', f: v.backups, to: ops, test: 'backups', none: 'none' }
  ] as { name: string; f: { count: number; bytes: number; oldest?: string }; to?: { name: string }; test: string; count?: string; none: string; noCount?: boolean }[]
})
</script>

<template>
  <div class="health-widgets" data-test="health-widgets">
    <LoadState :loading="loading && !status" :error="error" />
    <template v-if="s">
      <GoToCard class="mb-2" icon="bi-hdd" title="Storage" data-test="widget-storage">
        <template #side>
          <span class="stat-inline" title="the library">{{ size(s.library.bytes) }}</span>
          <span v-if="s.growth_week != null || s.growth_month != null" class="small text-secondary" data-test="growth">
            <span v-if="s.growth_week != null">{{ growth(s.growth_week) }} this week</span>
            <span v-if="s.growth_week != null && s.growth_month != null"> · </span>
            <span v-if="s.growth_month != null">{{ growth(s.growth_month) }} this month</span>
          </span>
        </template>
        <svg v-if="spark" class="spark" :viewBox="`0 0 ${spark.w} ${spark.h}`" preserveAspectRatio="none" aria-label="the library's size, the last 30 days">
          <polyline :points="spark.line" fill="none" stroke="var(--accent)" stroke-width="2" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
          <rect v-for="(p, i) in spark.pts" :key="i" :x="p.x - 50 / spark.pts.length" y="0" :width="100 / spark.pts.length" :height="spark.h" fill="transparent">
            <title>{{ p.tip }}</title>
          </rect>
        </svg>
        <div v-for="d in s.disks" :key="uses(d.uses)" class="mb-1" data-test="disk">
          <div class="d-flex small">
            <span class="me-auto">{{ uses(d.uses) }}</span>
            <span :class="d.low ? 'text-danger fw-semibold' : 'text-secondary'"><i v-if="d.low" class="bi bi-exclamation-triangle-fill me-1" />{{ size(d.free) }} free of {{ size(d.total) }}</span>
          </div>
          <div class="meter" role="meter" :aria-valuenow="used(d)" aria-valuemin="0" aria-valuemax="100" :title="`${used(d)}% used`">
            <div :class="['meter-fill', d.low ? 'bg-danger' : 'meter-ok']" :style="{ width: used(d) + '%' }" />
          </div>
        </div>
        <div class="mt-2">
          <GoToCard v-for="db in s.databases" :key="db.name" flat :title="`${cap(db.name)} database`">
            <template #side>
              <span class="num">{{ size(db.size) }}</span>
              <span class="detail" :class="db.stuck ? 'text-danger fw-semibold' : 'text-secondary'" :title="db.stuck ? `${size(db.backlog)} can't be written back` : 'write-ahead log'"><i v-if="db.stuck" class="bi bi-exclamation-triangle-fill me-1" />WAL {{ size(db.wal) }}</span>
            </template>
          </GoToCard>
          <GoToCard v-for="f in folders" :key="f.name" flat :title="f.name" :to="f.to" :data-test="f.test">
            <template #side>
              <span class="num">{{ size(f.f.bytes) }}</span>
              <span class="detail text-secondary" :title="f.f.oldest ? 'the oldest' : ''">
                <template v-if="f.count">{{ f.count }}</template>
                <TimeText v-else-if="f.noCount" :at="f.f.oldest" :none="f.none" />
                <template v-else-if="f.f.count">{{ f.f.count }} · <TimeText :at="f.f.oldest" /></template>
                <template v-else>{{ f.none }}</template>
              </span>
            </template>
          </GoToCard>
        </div>
      </GoToCard>

      <GoToCard class="mb-2" icon="bi-collection" title="Library" :to="{ name: 'library' }" data-test="widget-library">
        <template #side>
          <span><b>{{ s.library.mangas }}</b> <span class="text-secondary">mangas</span></span>
          <span><b>{{ s.library.chapters }}</b> <span class="text-secondary">chapters</span></span>
          <span><b>{{ s.library.files }}</b> <span class="text-secondary">files</span></span>
        </template>
        <template v-if="s.library.added || s.library.no_metadata || bands.length || markers">
          <GoToCard v-if="s.library.added" flat :title="`${s.library.added} added, no chapters yet`" :to="{ name: 'library', query: { 'hide.added': 'with chapters' } }" data-test="added" />
          <div class="d-flex flex-wrap gap-2 px-1">
            <span v-if="s.library.no_metadata">{{ s.library.no_metadata }} without metadata</span>
            <span v-if="bands.length" data-test="unapproved"
              >Matches to approve:<span v-for="b in bands" :key="b.band" :class="['match-pill', 'match-' + b.band, 'ms-1']" :title="`${b.n} ${bandNames[b.band]}`">{{ b.n }}</span></span
            >
            <span v-if="markers" data-test="markers">{{ plural(markers, 'marker') }} to write (L2, M4)</span>
          </div>
        </template>
      </GoToCard>

      <GoToCard class="mb-2" icon="bi-eye" title="Watches" :to="{ name: 'watches' }" data-test="widget-watches">
        <template #side>
          <span class="badge text-bg-success">{{ s.watches.active }} active</span>
          <span v-if="s.watches.paused" class="badge text-bg-secondary">{{ s.watches.paused }} paused</span>
          <span v-if="s.watches.held" class="badge text-bg-warning">{{ s.watches.held }} on hold</span>
          <span v-if="s.watches.failing" class="badge text-bg-danger">{{ s.watches.failing }} failing</span>
          <span v-if="s.watches.relink" class="badge text-bg-warning">{{ s.watches.relink }} to re-link</span>
        </template>
        <GoToCard v-if="s.watches.last_run" flat title="Last check" :to="{ name: 'run', params: { id: s.watches.last_run.id } }" data-test="last-run">
          <template #side>
            <TimeText :at="s.watches.last_run.started" />
            <span class="text-secondary">{{ plural(s.watches.last_run.watches, 'watch', 'watches') }}<template v-if="took(s.watches.last_run)"> in {{ took(s.watches.last_run) }}</template></span>
            <span v-if="s.watches.last_run.errors" class="text-danger">{{ s.watches.last_run.errors }} failed</span>
            <span v-if="s.watches.next_check" class="text-secondary">next <TimeText :at="s.watches.next_check" /></span>
          </template>
        </GoToCard>
        <div v-if="s.watches.overdue?.length" class="text-danger fw-semibold px-1" data-test="overdue"><i class="bi bi-exclamation-triangle-fill me-1" />{{ s.watches.overdue.length }} not checked for two ticks</div>
      </GoToCard>

      <GoToCard class="mb-2" icon="bi-globe2" title="Providers" :to="{ name: 'providers' }" data-test="widget-providers">
        <template #side>
          <span v-if="!providers.length" class="text-secondary">no watch checks this week</span>
          <span v-else class="text-secondary small">failed checks: 24 h · 7 days</span>
        </template>
        <template v-if="providers.length">
          <div v-for="p in providers" :key="p.provider" class="d-flex gap-3 px-1" data-test="provider-row">
            <ProviderName class="me-auto" :id="p.provider" icon />
            <span :class="p.failing ? 'text-danger fw-semibold' : p.day.errors ? '' : 'text-secondary'" :title="`${p.day.errors} of ${p.day.checks}: ${p.day.rate_limited} rate-limited, ${p.day.challenged} challenged, ${p.day.down} site down`">{{ p.day.errors }}/{{ p.day.checks }}</span>
            <span :class="p.week.errors ? '' : 'text-secondary'" :title="`${errorRate(p.week)}% failed: ${p.week.rate_limited} rate-limited, ${p.week.challenged} challenged, ${p.week.down} site down`">{{ p.week.errors }}/{{ p.week.checks }}</span>
          </div>
        </template>
      </GoToCard>

      <GoToCard v-if="s.jobs" class="mb-2" icon="bi-list-task" title="Jobs" :to="{ name: 'jobs' }" data-test="widget-jobs">
        <template #side>
          <span class="badge text-bg-info">{{ s.jobs.running }} running</span>
          <span class="badge text-bg-secondary">{{ s.jobs.queued }} queued</span>
          <span v-if="s.jobs.failed" class="badge text-bg-danger">{{ s.jobs.failed }} failed</span>
        </template>
        <div v-if="s.jobs.oldest_queued" class="px-1" :class="{ 'text-danger fw-semibold': s.jobs.stuck }"><i v-if="s.jobs.stuck" class="bi bi-exclamation-triangle-fill me-1" />Oldest queued <TimeText :at="s.jobs.oldest_queued" /></div>
      </GoToCard>

      <GoToCard v-if="s.accounts?.length || s.flaresolverr" class="mb-2" icon="bi-person-badge" title="Accounts" :to="st.allows('GET /v1/accounts') ? { name: 'accounts' } : undefined" data-test="widget-accounts">
        <div v-for="a in s.accounts ?? []" :key="a.service" class="d-flex px-1">
          <span class="me-auto">{{ a.service }} <span class="text-secondary">{{ a.user }}</span></span>
          <span v-if="a.expired" class="text-danger">expired</span>
          <span v-else-if="a.expires" class="text-secondary">expires <TimeText :at="a.expires" /></span>
        </div>
        <div v-if="s.flaresolverr" class="d-flex px-1" data-test="flaresolverr">
          <span class="me-auto">FlareSolverr</span>
          <span v-if="s.flaresolverr.reachable" class="text-success"><i class="bi bi-check-circle-fill me-1" />answers</span>
          <span v-else class="text-danger" :title="s.flaresolverr.error"><i class="bi bi-x-circle-fill me-1" />doesn't answer</span>
        </div>
      </GoToCard>

      <GoToCard class="mb-2" icon="bi-server" title="Server" data-test="widget-server">
        <template #side>
          <span>mangal {{ s.version }}</span>
          <span v-if="s.started" class="text-secondary">up since <TimeText :at="s.started" /></span>
        </template>
      </GoToCard>
      <div v-for="e in s.errors ?? []" :key="e" class="alert alert-warning py-1 small">{{ e }}</div>
    </template>
  </div>
</template>

<style scoped>
.stat-inline {
  font-size: 1.1rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.num {
  min-width: 4.5rem;
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.detail {
  min-width: 6.5rem;
  text-align: right;
}
.meter {
  height: 6px;
  border-radius: 3px;
  background: var(--bs-tertiary-bg);
  overflow: hidden;
}
.meter-fill {
  height: 100%;
  border-radius: 3px;
}
.meter-ok {
  background: var(--accent);
}
.spark {
  display: block;
  width: 100%;
  height: 28px;
  margin-bottom: 0.35rem;
}
</style>
