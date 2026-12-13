<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { HealthReport, HealthStatus } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import ProviderName from '@/components/ProviderName.vue'
import TimeText from '@/components/TimeText.vue'
import { plural, size } from '@/composables/format'
import { matchLevel, type MatchLevel } from '@/composables/match'
import { useMetadataSources } from '@/composables/metadataSources'
import { useStatus } from '@/stores/status'

// HealthWidgets is the health page's second column: how the server is doing, a card per
// domain linking to the page that owns its data (each link only with that page's
// permission). What warns is a finding in the main column too (A4-A8, W17).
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
</script>

<template>
  <div class="health-widgets" data-test="health-widgets">
    <LoadState :loading="loading && !status" :error="error" />
    <template v-if="s">
      <section class="card widget mb-3" data-test="widget-storage">
        <header class="widget-head"><i class="bi bi-hdd" /> Storage</header>
        <div class="card-body">
          <div v-for="d in s.disks" :key="uses(d.uses)" class="mb-2" data-test="disk">
            <div class="d-flex small">
              <span class="me-auto">{{ uses(d.uses) }}</span>
              <span :class="d.low ? 'text-danger fw-semibold' : 'text-secondary'"
                ><i v-if="d.low" class="bi bi-exclamation-triangle-fill me-1" />{{
                  size(d.free)
                }}
                free of {{ size(d.total) }}</span
              >
            </div>
            <div
              class="meter"
              role="meter"
              :aria-valuenow="used(d)"
              aria-valuemin="0"
              aria-valuemax="100"
              :title="`${used(d)}% used`"
            >
              <div
                :class="['meter-fill', d.low ? 'bg-danger' : 'meter-ok']"
                :style="{ width: used(d) + '%' }"
              />
            </div>
          </div>
          <div class="d-flex align-items-end gap-2 mt-3">
            <div>
              <div class="stat">{{ size(s.library.bytes) }}</div>
              <div class="small text-secondary">library</div>
            </div>
            <svg
              v-if="spark"
              class="spark ms-auto"
              :viewBox="`0 0 ${spark.w} ${spark.h}`"
              preserveAspectRatio="none"
              aria-label="the library's size, the last 30 days"
            >
              <polyline
                :points="spark.line"
                fill="none"
                stroke="var(--accent)"
                stroke-width="2"
                vector-effect="non-scaling-stroke"
                stroke-linejoin="round"
              />
              <rect
                v-for="(p, i) in spark.pts"
                :key="i"
                :x="p.x - 50 / spark.pts.length"
                y="0"
                :width="100 / spark.pts.length"
                :height="spark.h"
                fill="transparent"
              >
                <title>{{ p.tip }}</title>
              </rect>
            </svg>
          </div>
          <div
            v-if="s.growth_week != null || s.growth_month != null"
            class="small text-secondary mb-2"
            data-test="growth"
          >
            <span v-if="s.growth_week != null">{{ growth(s.growth_week) }} this week</span>
            <span v-if="s.growth_week != null && s.growth_month != null"> · </span>
            <span v-if="s.growth_month != null">{{ growth(s.growth_month) }} this month</span>
          </div>
          <table class="table table-sm small mb-0 mt-2">
            <tbody>
              <tr v-for="db in s.databases" :key="db.name">
                <td>{{ cap(db.name) }} database</td>
                <td class="text-end">{{ size(db.size) }}</td>
                <td
                  class="text-end"
                  :class="db.stuck ? 'text-danger fw-semibold' : 'text-secondary'"
                  :title="
                    db.stuck ? `${size(db.backlog)} can't be written back` : 'write-ahead log'
                  "
                >
                  <i v-if="db.stuck" class="bi bi-exclamation-triangle-fill me-1" />WAL
                  {{ size(db.wal) }}
                </td>
              </tr>
              <tr v-if="st.allows('GET /v1/logs/files')">
                <td><RouterLink :to="{ name: 'logs' }">Logs</RouterLink></td>
                <td class="text-end">{{ size(s.logs.bytes) }}</td>
                <td class="text-end text-secondary">
                  {{ plural(s.logs.count, 'file') }}
                </td>
              </tr>
              <tr data-test="covers">
                <td>Covers</td>
                <td class="text-end">{{ size(s.covers.bytes) }}</td>
                <td class="text-end text-secondary" :title="s.covers.oldest ? 'the oldest' : ''">
                  <template v-if="s.covers.count"
                    >{{ s.covers.count }} · <TimeText :at="s.covers.oldest" /></template
                  ><template v-else>none</template>
                </td>
              </tr>
              <tr>
                <td>
                  <RouterLink v-if="st.allows('GET /v1/library/trash')" :to="{ name: 'trash' }"
                    >Trash</RouterLink
                  ><span v-else>Trash</span>
                </td>
                <td class="text-end">{{ size(s.trash.bytes) }}</td>
                <td class="text-end text-secondary">
                  <TimeText :at="s.trash.oldest" none="empty" />
                </td>
              </tr>
              <tr
                v-for="f in [
                  { name: 'Undo snapshots', f: s.snapshots },
                  { name: 'Backups', f: s.backups }
                ]"
                :key="f.name"
              >
                <td>
                  <RouterLink v-if="st.allows('GET /v1/ops')" :to="{ name: 'ops' }">{{
                    f.name
                  }}</RouterLink
                  ><span v-else>{{ f.name }}</span>
                </td>
                <td class="text-end">{{ size(f.f.bytes) }}</td>
                <td class="text-end text-secondary" :title="f.f.oldest ? 'the oldest' : ''">
                  <template v-if="f.f.count"
                    >{{ f.f.count }} · <TimeText :at="f.f.oldest" /></template
                  ><template v-else>none</template>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section class="card widget mb-3" data-test="widget-library">
        <header class="widget-head">
          <i class="bi bi-collection" /> Library
          <RouterLink :to="{ name: 'library' }" class="ms-auto">Library ›</RouterLink>
        </header>
        <div class="card-body">
          <div class="d-flex gap-3 mb-2">
            <div>
              <div class="stat">{{ s.library.mangas }}</div>
              <div class="small text-secondary">mangas</div>
            </div>
            <div>
              <div class="stat">{{ s.library.chapters }}</div>
              <div class="small text-secondary">chapters</div>
            </div>
            <div>
              <div class="stat">{{ s.library.files }}</div>
              <div class="small text-secondary">files</div>
            </div>
          </div>
          <div class="small d-flex flex-column gap-1">
            <span v-if="s.library.added" data-test="added"
              ><RouterLink :to="{ name: 'library', query: { 'hide.added': 'with chapters' } }"
                >{{ s.library.added }} added</RouterLink
              >, no chapters yet</span
            >
            <span :class="{ 'text-secondary': !s.library.no_metadata }"
              >{{ s.library.no_metadata }} without metadata</span
            >
            <span v-if="bands.length" data-test="unapproved"
              >Matches to approve:
              <span
                v-for="b in bands"
                :key="b.band"
                :class="['match-pill', 'match-' + b.band, 'ms-1']"
                :title="`${b.n} ${bandNames[b.band]}`"
                >{{ b.n }}</span
              >
            </span>
            <span v-if="markers" data-test="markers"
              >{{ plural(markers, 'marker') }} to write (L2, M4)</span
            >
          </div>
        </div>
      </section>

      <section class="card widget mb-3" data-test="widget-watches">
        <header class="widget-head">
          <i class="bi bi-eye" /> Watches
          <RouterLink :to="{ name: 'watches' }" class="ms-auto">Watches ›</RouterLink>
        </header>
        <div class="card-body small">
          <div class="d-flex flex-wrap gap-1 mb-2">
            <span class="badge text-bg-success">{{ s.watches.active }} active</span>
            <span v-if="s.watches.paused" class="badge text-bg-secondary"
              >{{ s.watches.paused }} paused</span
            >
            <span v-if="s.watches.held" class="badge text-bg-warning"
              >{{ s.watches.held }} on hold</span
            >
            <span v-if="s.watches.failing" class="badge text-bg-danger"
              >{{ s.watches.failing }} failing</span
            >
            <span v-if="s.watches.relink" class="badge text-bg-warning"
              >{{ s.watches.relink }} to re-link</span
            >
          </div>
          <div v-if="s.watches.last_run">
            Last check
            <RouterLink :to="{ name: 'run', params: { id: s.watches.last_run.id } }"
              ><TimeText :at="s.watches.last_run.started"
            /></RouterLink>
            <span class="text-secondary">
              · {{ plural(s.watches.last_run.watches, 'watch', 'watches')
              }}<template v-if="took(s.watches.last_run)">
                in {{ took(s.watches.last_run) }}</template
              ></span
            >
            <span v-if="s.watches.last_run.errors" class="text-danger">
              · {{ s.watches.last_run.errors }} failed</span
            >
          </div>
          <div v-else class="text-secondary">No check yet</div>
          <div v-if="s.watches.next_check">Next <TimeText :at="s.watches.next_check" /></div>
          <div
            v-if="s.watches.overdue?.length"
            class="text-danger fw-semibold mt-1"
            data-test="overdue"
          >
            <i class="bi bi-exclamation-triangle-fill me-1" />{{ s.watches.overdue.length }} not
            checked for two ticks
          </div>
        </div>
      </section>

      <section class="card widget mb-3" data-test="widget-providers">
        <header class="widget-head">
          <i class="bi bi-globe2" /> Providers
          <RouterLink :to="{ name: 'providers' }" class="ms-auto">Providers ›</RouterLink>
        </header>
        <div class="card-body small">
          <p v-if="!providers.length" class="text-secondary mb-0">No watch checks this week.</p>
          <table v-else class="table table-sm mb-0">
            <thead>
              <tr class="text-secondary">
                <th class="fw-normal">failed checks</th>
                <th class="fw-normal text-end">24 h</th>
                <th class="fw-normal text-end">7 days</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in providers" :key="p.provider" data-test="provider-row">
                <td><ProviderName :id="p.provider" icon /></td>
                <td
                  class="text-end"
                  :class="
                    p.failing ? 'text-danger fw-semibold' : p.day.errors ? '' : 'text-secondary'
                  "
                  :title="`${p.day.errors} of ${p.day.checks}: ${p.day.rate_limited} rate-limited, ${p.day.challenged} challenged, ${p.day.down} site down`"
                >
                  {{ p.day.errors }}/{{ p.day.checks }}
                </td>
                <td
                  class="text-end"
                  :class="p.week.errors ? '' : 'text-secondary'"
                  :title="`${errorRate(p.week)}% failed: ${p.week.rate_limited} rate-limited, ${p.week.challenged} challenged, ${p.week.down} site down`"
                >
                  {{ p.week.errors }}/{{ p.week.checks }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="s.jobs" class="card widget mb-3" data-test="widget-jobs">
        <header class="widget-head">
          <i class="bi bi-list-task" /> Jobs
          <RouterLink :to="{ name: 'jobs' }" class="ms-auto">Jobs ›</RouterLink>
        </header>
        <div class="card-body small">
          <div class="d-flex flex-wrap gap-1">
            <span class="badge text-bg-info">{{ s.jobs.running }} running</span>
            <span class="badge text-bg-secondary">{{ s.jobs.queued }} queued</span>
            <span v-if="s.jobs.failed" class="badge text-bg-danger"
              >{{ s.jobs.failed }} failed</span
            >
          </div>
          <div
            v-if="s.jobs.oldest_queued"
            class="mt-1"
            :class="{ 'text-danger fw-semibold': s.jobs.stuck }"
          >
            <i v-if="s.jobs.stuck" class="bi bi-exclamation-triangle-fill me-1" />Oldest queued
            <TimeText :at="s.jobs.oldest_queued" />
          </div>
        </div>
      </section>

      <section
        v-if="s.accounts?.length || s.flaresolverr"
        class="card widget mb-3"
        data-test="widget-accounts"
      >
        <header class="widget-head">
          <i class="bi bi-person-badge" /> Accounts
          <RouterLink
            v-if="st.allows('GET /v1/accounts')"
            :to="{ name: 'accounts' }"
            class="ms-auto"
            >Accounts ›</RouterLink
          >
        </header>
        <div class="card-body small">
          <div v-for="a in s.accounts ?? []" :key="a.service" class="d-flex">
            <span class="me-auto"
              >{{ a.service }} <span class="text-secondary">{{ a.user }}</span></span
            >
            <span v-if="a.expired" class="text-danger">expired</span>
            <span v-else-if="a.expires" class="text-secondary"
              >expires <TimeText :at="a.expires"
            /></span>
          </div>
          <div v-if="s.flaresolverr" class="d-flex" data-test="flaresolverr">
            <span class="me-auto">FlareSolverr</span>
            <span v-if="s.flaresolverr.reachable" class="text-success"
              ><i class="bi bi-check-circle-fill me-1" />answers</span
            >
            <span v-else class="text-danger" :title="s.flaresolverr.error"
              ><i class="bi bi-x-circle-fill me-1" />doesn't answer</span
            >
          </div>
        </div>
      </section>

      <section class="card widget mb-3" data-test="widget-server">
        <header class="widget-head"><i class="bi bi-server" /> Server</header>
        <div class="card-body small d-flex">
          <span class="me-auto">mangal {{ s.version }}</span>
          <span v-if="s.started" class="text-secondary">up since <TimeText :at="s.started" /></span>
        </div>
      </section>
      <div v-for="e in s.errors ?? []" :key="e" class="alert alert-warning py-1 small">{{ e }}</div>
    </template>
  </div>
</template>

<style scoped>
.widget-head {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.5rem 0.75rem 0;
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--bs-secondary-color);
}
.widget-head a {
  text-transform: none;
  letter-spacing: 0;
  font-weight: normal;
  font-size: 0.8rem;
}
.widget .card-body {
  padding: 0.5rem 0.75rem 0.75rem;
}
.stat {
  font-size: 1.35rem;
  font-weight: 600;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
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
  width: 55%;
  height: 32px;
}
.widget .table td,
.widget .table th {
  padding: 0.15rem 0.25rem;
}
</style>
