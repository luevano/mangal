<script setup lang="ts">
import { stateClass } from '@/composables/jobKinds'
import { computed, ref } from 'vue'
import type { HealthReport, HealthStatus } from '@/api/schemas'
import FileChip from '@/components/FileChip.vue'
import GoToCard from '@/components/GoToCard.vue'
import LoadState from '@/components/LoadState.vue'
import ProviderName from '@/components/ProviderName.vue'
import StackedBar from '@/components/StackedBar.vue'
import ServiceName from '@/components/ServiceName.vue'
import TimeText from '@/components/TimeText.vue'
import NoteBox from '@/components/NoteBox.vue'
import { date, size } from '@/composables/format'
import { groupPieces, OTHER, type Piece } from '@/composables/stacked'
import { matchLevel, type MatchLevel } from '@/composables/match'
import { useMetadataSources } from '@/composables/metadataSources'
import { useStatus } from '@/stores/status'
import { useI18n } from 'vue-i18n'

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
const { t, te } = useI18n()
const sources = useMetadataSources()

const s = computed(() => props.status)
const used = (d: { total: number; free: number }) =>
  d.total > 0 ? Math.round(((d.total - d.free) * 100) / d.total) : 0
const cap = (w: string) => w.charAt(0).toUpperCase() + w.slice(1)
const uses = (list: string[]) => cap(list.join(', '))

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
const bandName = (b: MatchLevel) => t(`health.widget.band.${b}`)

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
    ? t('health.widget.took_s', { n: sec })
    : sec < 3600
      ? t('health.widget.took_min', { n: Math.round(sec / 60) })
      : t('health.widget.took_h', { n: (sec / 3600).toFixed(1) })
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
    {
      name: t('health.widget.logs'),
      f: v.logs,
      to: st.allows('GET /v1/logs/files') ? { name: 'logs' } : undefined,
      test: 'logs',
      piece: 'logs',
      count: t('health.widget.files', v.logs.count),
      none: t('health.widget.none')
    },
    {
      name: t('health.widget.covers'),
      f: v.covers,
      test: 'covers',
      piece: 'covers',
      none: t('health.widget.none')
    },
    {
      name: t('health.widget.trash'),
      f: v.trash,
      to: st.allows('GET /v1/library/trash') ? { name: 'trash' } : undefined,
      test: 'trash',
      piece: 'trash',
      none: t('health.widget.empty'),
      noCount: true
    },
    {
      name: t('health.widget.snapshots'),
      f: v.snapshots,
      to: ops,
      test: 'snapshots',
      piece: 'backups',
      none: t('health.widget.none')
    },
    {
      name: t('health.widget.backups'),
      f: v.backups,
      to: ops,
      test: 'backups',
      piece: 'backups',
      none: t('health.widget.none')
    }
  ] as {
    name: string
    f: { count: number; bytes: number; oldest?: string }
    to?: { name: string }
    test: string
    piece: string
    count?: string
    none: string
    noCount?: boolean
  }[]
})

// the storage bar (StackedBar): the server's parts in its order (their colours), those under
// 20 MB grouped into Other; active are the pieces hovered, in the bar, its legend or the rows
const OTHER_UNDER = 20e6
const pieces = computed(() =>
  (s.value?.storage ?? []).map((p) => ({
    key: p.name,
    label: te(p.code) ? t(p.code) : p.name,
    value: p.bytes
  }))
)
const total = computed(() => pieces.value.reduce((n, p) => n + p.value, 0))
const active = ref<string[]>([])
const share = (bytes: number) => {
  const pc = total.value ? (bytes * 100) / total.value : 0
  return pc > 0 && pc < 1 ? '<1' : String(Math.round(pc))
}

type Database = NonNullable<HealthStatus['databases']>[number]
interface Row {
  test: string
  title: string
  bytes: number
  // the pieces it stands for (hovered: highlighted in the bar), on when they're hovered
  keys: string[]
  on?: boolean
  // its piece's colour (0: Other), sub: one of Other's, listed under it
  slot?: number
  sub?: boolean
  to?: { name: string }
  db?: Database
  f?: (typeof folders.value)[number]
  detail?: string
}
// every part of the bar is a row, in the bar's order: Other's under an Other row, the empty
// ones last
const rows = computed<Row[]>(() => {
  const v = s.value
  if (!v) return []
  const all: (Row & { piece: string })[] = [
    {
      test: 'row-library',
      piece: 'library',
      title: t('health.storage.library'),
      bytes: v.library.bytes,
      keys: [],
      detail: t('health.widget.files', v.library.files)
    },
    {
      test: 'row-versions',
      piece: 'versions',
      title: t('health.storage.versions'),
      bytes: v.versions.bytes,
      keys: [],
      detail: v.versions.count
        ? t('health.widget.files', v.versions.count)
        : t('health.widget.none')
    },
    ...v.databases.map((db) => ({
      test: 'row-' + db.name,
      piece: db.name,
      title: t('health.widget.database', { name: cap(db.name) }),
      bytes: db.size + db.wal,
      keys: [],
      db
    })),
    ...folders.value.map((f) => ({
      test: f.test,
      piece: f.piece,
      title: f.name,
      bytes: f.f.bytes,
      keys: [],
      to: f.to,
      f
    }))
  ]
  const on = (keys: string[]) => keys.length > 0 && keys.every((k) => active.value.includes(k))
  const out: Row[] = []
  const placed = new Set<string>()
  for (const p of groupPieces(pieces.value, OTHER_UNDER)) {
    const sub = p.key === OTHER
    if (sub) {
      const keys = p.members.map((m) => m.key)
      out.push({
        test: 'row-other',
        title: p.label,
        bytes: p.value,
        keys,
        on: on(keys),
        slot: 0,
        detail: ''
      })
    }
    for (const m of p.members)
      for (const r of all.filter((r) => r.piece === m.key && !placed.has(r.test))) {
        placed.add(r.test)
        out.push({ ...r, keys: [m.key], on: on([m.key]), slot: sub ? undefined : p.slot, sub })
      }
  }
  for (const r of all.filter((r) => !placed.has(r.test)))
    out.push({ ...r, keys: [r.piece], on: on([r.piece]) })
  return out
})

// the storage over the days: the recorded ones before today, then today's live numbers
// (the pieces), each a size per piece; the graph, the growth and "since" all read it
type DayKey = (typeof DAY_KEYS)[number]
const DAY_KEYS = [
  'library',
  'versions',
  'covers',
  'data',
  'cache',
  'logs',
  'trash',
  'backups'
] as const
// recorded later: a day without them is compared without them
const LATER: DayKey[] = ['versions', 'covers']
const today = computed(() => (s.value ? new Date(s.value.taken).toISOString().slice(0, 10) : ''))
const series = computed(() => {
  const v = s.value
  if (!v) return []
  const live = Object.fromEntries(pieces.value.map((p) => [p.key, p.value]))
  return [
    ...v.days
      .filter((d) => d.day < today.value)
      .map((d) => ({ day: d.day, at: (k: string) => d[k as DayKey] ?? 0 })),
    { day: today.value, at: (k: string) => live[k] ?? 0 }
  ]
})
// the change from the last day recorded on or before `day` to now, nil without one; tip
// names the two ends
function changeSince(day: string): { n: number; tip: string } | undefined {
  const days = series.value.slice(0, -1)
  const now = series.value[series.value.length - 1]
  const prev = [...days].reverse().find((d) => d.day <= day)
  if (!prev || !now) return undefined
  return {
    n: DAY_KEYS.reduce(
      (n, k) => (LATER.includes(k) && !prev.at(k) ? n : n + now.at(k) - prev.at(k)),
      0
    ),
    tip: t('health.widget.growth_tip', { from: prev.day, to: date(s.value?.taken) })
  }
}
const daysAgo = (n: number) =>
  new Date(new Date(today.value).getTime() - n * 864e5).toISOString().slice(0, 10)
const week = computed(() => (s.value ? changeSince(daysAgo(7)) : undefined))
const month = computed(() => (s.value ? changeSince(daysAgo(30)) : undefined))
// since the last day recorded before today
const since = computed(() => {
  const prev = series.value[series.value.length - 2]
  if (!prev || !total.value) return undefined
  const { n, tip } = changeSince(prev.day)!
  return {
    tip,
    text:
      prev.day === daysAgo(1)
        ? t('health.widget.since_yesterday', { size: growth(n) })
        : t('health.widget.since_day', { size: growth(n), day: prev.day })
  }
})

// the days stacked by piece in the bar's colours (Other's together), zoomed to their range so
// the change shows: the bottom piece keeps a band, cut under it
const spark = computed(() => {
  const days = series.value
  if (days.length < 2) return undefined
  const parts = groupPieces(pieces.value, OTHER_UNDER)
  const tops = days.map((d) => {
    let n = 0
    return parts.map((p) => (n += p.members.reduce((m, x) => m + d.at(x.key), 0)))
  })
  const totals = tops.map((t) => t[t.length - 1] ?? 0)
  const hi = Math.max(...totals)
  const floor = Math.min(...tops.map((t) => t[0] ?? 0))
  const lo = Math.max(0, floor - (hi - floor) * 0.25)
  const w = 100
  const h = 28
  const x = (i: number) => ((i * w) / (days.length - 1)).toFixed(2)
  const y = (v: number) => (hi === lo ? h / 2 : h - ((v - lo) * (h - 2)) / (hi - lo)).toFixed(2)
  const areas = parts.map((p, j) => ({
    key: p.key,
    slot: p.slot,
    keys: p.members.map((m) => m.key),
    points: [
      ...days.map((_, i) => `${x(i)},${y(tops[i]![j]!)}`),
      ...days.map((_, i) => `${x(i)},${j ? y(tops[i]![j - 1]!) : h}`).reverse()
    ].join(' ')
  }))
  const pts = days.map((d, i) => ({ x: Number(x(i)), tip: `${d.day}: ${size(totals[i]!)}` }))
  return { w, h, pts, areas }
})

// a bar per disk: the pieces whose files are on it (the library's folder holds the versions,
// covers and trash, the data's the backups) at their real size, then its other files; no
// disks known: one bar of the pieces
const DISK_OF: Record<string, string> = {
  versions: 'library',
  covers: 'library',
  trash: 'library',
  backups: 'data'
}
interface Bar {
  key: string
  pieces: Piece[]
  disk?: NonNullable<HealthStatus['disks']>[number]
  capacity?: number
  rest?: Piece
  sum?: number
}
// the disk bars show mangal's storage only, or (the overview clicked) the whole disk
const wholeDisk = ref(false)
const bars = computed<Bar[]>(() => {
  const disks = s.value?.disks ?? []
  if (!disks.length) return [{ key: 'all', pieces: pieces.value }]
  const home = (p: Piece) =>
    Math.max(
      0,
      disks.findIndex((d) => d.uses.includes(DISK_OF[p.key] ?? p.key))
    )
  return disks.map((d, i) => {
    const mine = pieces.value.map((p) => (home(p) === i ? p : { ...p, value: 0 }))
    const sum = mine.reduce((n, p) => n + p.value, 0)
    return {
      key: uses(d.uses),
      disk: d,
      pieces: mine,
      sum,
      capacity: d.total,
      rest: {
        key: `rest-${i}`,
        label: t('health.widget.disk_rest'),
        value: Math.max(0, d.total - d.free - sum)
      }
    }
  })
})
</script>

<template>
  <div class="health-widgets" data-test="health-widgets">
    <LoadState :loading="loading && !status" :error="error" />
    <template v-if="s">
      <GoToCard
        class="mb-2"
        icon="bi-hdd"
        :title="t('health.widget.storage')"
        data-test="widget-storage"
      >
        <template #side>
          <span class="stat-inline" :title="t('health.widget.the_total')">{{ size(total) }}</span>
          <span v-if="week || month" class="small text-secondary" data-test="growth">
            <span v-if="week" :title="week.tip">{{
              t('health.widget.this_week', { size: growth(week.n) })
            }}</span>
            <span v-if="week && month"> · </span>
            <span v-if="month" :title="month.tip">{{
              t('health.widget.this_month', { size: growth(month.n) })
            }}</span>
          </span>
        </template>
        <svg
          v-if="spark"
          class="spark"
          :viewBox="`0 0 ${spark.w} ${spark.h}`"
          preserveAspectRatio="none"
          :aria-label="t('health.widget.spark')"
        >
          <polygon
            v-for="a in spark.areas"
            :key="a.key"
            :points="a.points"
            :fill="a.slot ? `var(--mg-chart-${a.slot})` : 'var(--mg-chart-other)'"
            class="spark-area"
            :class="{ 'spark-dim': active.length && !a.keys.some((k) => active.includes(k)) }"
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
        <div
          v-for="(b, i) in bars"
          :key="b.key"
          :class="{ 'border-top pt-2 mt-3': i }"
          data-test="disk"
        >
          <div v-if="b.disk" class="d-flex gap-2 small">
            <FileChip v-if="b.disk.mount" :path="b.disk.mount" />
            <span class="me-auto">{{ b.key }}</span>
            <span
              :class="b.disk.low ? 'text-danger fw-semibold' : 'text-secondary'"
              :title="t('health.widget.used', { n: used(b.disk) })"
              ><i v-if="b.disk.low" class="bi bi-exclamation-triangle-fill me-1" />{{
                t('health.widget.free_of', { free: size(b.disk.free), total: size(b.disk.total) })
              }}</span
            >
          </div>
          <div v-if="b.disk && b.rest" class="d-flex justify-content-end mt-1 mb-1">
            <button
              type="button"
              class="disk-overview"
              :class="{ 'disk-overview-on': wholeDisk, 'disk-low': b.disk.low }"
              :aria-pressed="wholeDisk"
              :aria-label="t('health.widget.disk_overview')"
              data-test="disk-overview"
              @click="wholeDisk = !wholeDisk"
            >
              <span
                class="disk-mangal"
                :style="{ flexGrow: b.sum }"
                :title="t('common.stacked.piece_of', { name: 'mangal', value: size(b.sum!) })"
              />
              <span
                class="stacked-rest"
                :style="{ flexGrow: b.rest.value }"
                :title="
                  t('common.stacked.piece_of', { name: b.rest.label, value: size(b.rest.value) })
                "
              />
              <span
                :style="{ flexGrow: b.disk.free }"
                :title="t('health.widget.disk_free', { size: size(b.disk.free) })"
              />
            </button>
          </div>
          <StackedBar
            v-model:active="active"
            :class="{ 'disk-low': wholeDisk && b.disk?.low }"
            :pieces="b.pieces"
            :capacity="wholeDisk ? b.capacity : undefined"
            :rest="wholeDisk ? b.rest : undefined"
            :label="t('health.widget.storage_bar', { total: size(total) })"
            :format="size"
            :other="OTHER_UNDER"
          >
            <template v-if="since && i === bars.length - 1" #end
              ><span class="text-secondary" :title="since.tip" data-test="storage-since">{{
                since.text
              }}</span></template
            >
          </StackedBar>
        </div>
        <div class="mt-2 storage-rows" data-test="storage-rows">
          <GoToCard
            v-for="r in rows"
            :key="r.test"
            flat
            :class="{ 'storage-on': r.on, 'storage-sub': r.sub }"
            :title="r.title"
            :to="r.to"
            :data-test="r.test"
            @mouseenter="active = r.keys"
            @mouseleave="active = []"
          >
            <template #title
              ><span :title="r.title"
                ><span
                  v-if="!r.sub"
                  class="storage-dot"
                  :class="
                    r.slot === undefined ? '' : r.slot ? `stacked-c${r.slot}` : 'stacked-other'
                  "
                  aria-hidden="true"
                />{{ r.title }}</span
              ></template
            >
            <template #side>
              <span class="num">{{ size(r.bytes) }}</span>
              <span class="share" :title="t('health.widget.share_title')">{{
                t('health.widget.share', { n: share(r.bytes) })
              }}</span>
              <span
                v-if="r.db"
                class="detail"
                :class="r.db.stuck ? 'text-danger fw-semibold' : 'text-secondary'"
                :title="
                  r.db.stuck
                    ? t('health.widget.wal_stuck', { size: size(r.db.backlog) })
                    : t('health.widget.wal_title')
                "
                ><i v-if="r.db.stuck" class="bi bi-exclamation-triangle-fill me-1" />{{
                  t('health.widget.wal', { size: size(r.db.wal) })
                }}</span
              >
              <span
                v-else-if="r.f"
                class="detail text-secondary"
                :title="r.f.f.oldest ? t('health.widget.the_oldest') : ''"
              >
                <template v-if="r.f.count">{{ r.f.count }}</template>
                <TimeText v-else-if="r.f.noCount" :at="r.f.f.oldest" :none="r.f.none" />
                <template v-else-if="r.f.f.count"
                  >{{ r.f.f.count }} · <TimeText :at="r.f.f.oldest"
                /></template>
                <template v-else>{{ r.f.none }}</template>
              </span>
              <span v-else class="detail text-secondary">{{ r.detail }}</span>
            </template>
          </GoToCard>
        </div>
      </GoToCard>

      <GoToCard
        class="mb-2"
        icon="bi-collection"
        :title="t('health.widget.library')"
        :to="{ name: 'library' }"
        data-test="widget-library"
      >
        <template #side>
          <i18n-t keypath="health.widget.count_mangas" tag="span" scope="global"
            ><template #n
              ><b>{{ s.library.mangas }}</b></template
            ></i18n-t
          >
          <i18n-t keypath="health.widget.count_chapters" tag="span" scope="global"
            ><template #n
              ><b>{{ s.library.chapters }}</b></template
            ></i18n-t
          >
          <i18n-t keypath="health.widget.count_files" tag="span" scope="global"
            ><template #n
              ><b>{{ s.library.files }}</b></template
            ></i18n-t
          >
        </template>
        <template v-if="s.library.added || s.library.no_metadata || bands.length || markers">
          <GoToCard
            v-if="s.library.added"
            flat
            :title="t('health.widget.added', { n: s.library.added })"
            :to="{ name: 'library', query: { 'hide.added': 'with chapters' } }"
            data-test="added"
          />
          <div class="d-flex flex-wrap gap-2 px-1">
            <span v-if="s.library.no_metadata">{{
              t('health.widget.no_metadata', { n: s.library.no_metadata })
            }}</span>
            <span v-if="bands.length" data-test="unapproved"
              >{{ t('health.widget.matches')
              }}<span
                v-for="b in bands"
                :key="b.band"
                :class="['match-pill', 'match-' + b.band, 'ms-1']"
                :title="`${b.n} ${bandName(b.band)}`"
                >{{ b.n }}</span
              ></span
            >
            <span v-if="markers" data-test="markers">{{
              t('health.widget.markers', markers)
            }}</span>
          </div>
        </template>
      </GoToCard>

      <GoToCard
        class="mb-2"
        icon="bi-eye"
        :title="t('health.widget.watches')"
        :to="{ name: 'watches' }"
        data-test="widget-watches"
      >
        <template #side>
          <span class="badge" :class="stateClass.active">{{
            t('health.widget.active', { n: s.watches.active })
          }}</span>
          <span v-if="s.watches.paused" class="badge" :class="stateClass.paused">{{
            t('health.widget.paused', { n: s.watches.paused })
          }}</span>
          <span v-if="s.watches.held" class="badge" :class="stateClass.held">{{
            t('health.widget.held', { n: s.watches.held })
          }}</span>
          <span v-if="s.watches.failing" class="badge text-bg-danger">{{
            t('health.widget.failing', { n: s.watches.failing })
          }}</span>
          <span v-if="s.watches.relink" class="badge text-bg-warning">{{
            t('health.widget.relink', { n: s.watches.relink })
          }}</span>
        </template>
        <GoToCard
          v-if="s.watches.last_run"
          flat
          :title="t('health.widget.last_check')"
          :to="{ name: 'run', params: { id: s.watches.last_run.id } }"
          data-test="last-run"
        >
          <template #side>
            <TimeText :at="s.watches.last_run.started" />
            <span class="text-secondary">{{
              took(s.watches.last_run)
                ? t(
                    'health.widget.watches_in',
                    { took: took(s.watches.last_run) },
                    s.watches.last_run.watches
                  )
                : t('health.widget.watches_n', s.watches.last_run.watches)
            }}</span>
            <span v-if="s.watches.last_run.errors" class="text-danger">{{
              t('health.widget.failed', { n: s.watches.last_run.errors })
            }}</span>
            <i18n-t
              v-if="s.watches.next_check"
              keypath="health.widget.next"
              tag="span"
              class="text-secondary"
              scope="global"
              ><template #at><TimeText :at="s.watches.next_check" /></template
            ></i18n-t>
          </template>
        </GoToCard>
        <div
          v-if="s.watches.overdue?.length"
          class="text-danger fw-semibold px-1"
          data-test="overdue"
        >
          <i class="bi bi-exclamation-triangle-fill me-1" />{{
            t('health.widget.overdue', { n: s.watches.overdue.length })
          }}
        </div>
      </GoToCard>

      <GoToCard
        class="mb-2"
        icon="bi-globe2"
        :title="t('health.widget.providers')"
        :to="{ name: 'providers' }"
        data-test="widget-providers"
      >
        <template #side>
          <span v-if="!providers.length" class="text-secondary">{{
            t('health.widget.no_checks')
          }}</span>
          <span v-else class="text-secondary small">{{ t('health.widget.failed_checks') }}</span>
        </template>
        <template v-if="providers.length">
          <div
            v-for="p in providers"
            :key="p.provider"
            class="d-flex gap-3 px-1"
            data-test="provider-row"
          >
            <ProviderName class="me-auto" :id="p.provider" />
            <span
              :class="p.failing ? 'text-danger fw-semibold' : p.day.errors ? '' : 'text-secondary'"
              :title="
                t('health.widget.day_title', {
                  errors: p.day.errors,
                  checks: p.day.checks,
                  limited: p.day.rate_limited,
                  challenged: p.day.challenged,
                  down: p.day.down
                })
              "
              >{{ p.day.errors }}/{{ p.day.checks }}</span
            >
            <span
              :class="p.week.errors ? '' : 'text-secondary'"
              :title="
                t('health.widget.week_title', {
                  rate: errorRate(p.week),
                  limited: p.week.rate_limited,
                  challenged: p.week.challenged,
                  down: p.week.down
                })
              "
              >{{ p.week.errors }}/{{ p.week.checks }}</span
            >
          </div>
        </template>
      </GoToCard>

      <GoToCard
        v-if="s.jobs"
        class="mb-2"
        icon="bi-list-task"
        :title="t('health.widget.jobs')"
        :to="{ name: 'jobs' }"
        data-test="widget-jobs"
      >
        <template #side>
          <span class="badge text-bg-info">{{
            t('health.widget.running', { n: s.jobs.running })
          }}</span>
          <span class="badge text-bg-secondary">{{
            t('health.widget.queued', { n: s.jobs.queued })
          }}</span>
          <span v-if="s.jobs.failed" class="badge text-bg-danger">{{
            t('health.widget.failed', { n: s.jobs.failed })
          }}</span>
        </template>
        <div
          v-if="s.jobs.oldest_queued"
          class="px-1"
          :class="{ 'text-danger fw-semibold': s.jobs.stuck }"
        >
          <i v-if="s.jobs.stuck" class="bi bi-exclamation-triangle-fill me-1" /><i18n-t
            keypath="health.widget.oldest_queued"
            tag="span"
            scope="global"
            ><template #at><TimeText :at="s.jobs.oldest_queued" /></template
          ></i18n-t>
        </div>
      </GoToCard>

      <GoToCard
        v-if="s.accounts?.length || s.flaresolverr"
        class="mb-2"
        icon="bi-person-badge"
        :title="t('health.widget.accounts')"
        :to="st.allows('GET /v1/accounts') ? { name: 'accounts' } : undefined"
        data-test="widget-accounts"
      >
        <div v-for="a in s.accounts ?? []" :key="a.service" class="d-flex px-1">
          <span class="me-auto"
            ><ServiceName :name="a.service" />
            <span class="text-secondary">{{ a.user }}</span></span
          >
          <span v-if="a.expired" class="text-danger">{{ t('health.widget.expired') }}</span>
          <i18n-t
            v-else-if="a.expires"
            keypath="health.widget.expires"
            tag="span"
            class="text-secondary"
            scope="global"
            ><template #at><TimeText :at="a.expires" /></template
          ></i18n-t>
        </div>
        <div v-if="s.flaresolverr" class="d-flex px-1" data-test="flaresolverr">
          <span class="me-auto">FlareSolverr</span>
          <span v-if="s.flaresolverr.reachable" class="text-success"
            ><i class="bi bi-check-circle-fill me-1" />{{ t('health.widget.answers') }}</span
          >
          <span v-else class="text-danger" :title="s.flaresolverr.error"
            ><i class="bi bi-x-circle-fill me-1" />{{ t('health.widget.no_answer') }}</span
          >
        </div>
      </GoToCard>

      <GoToCard
        class="mb-2"
        icon="bi-server"
        :title="t('health.widget.server')"
        data-test="widget-server"
      >
        <template #side>
          <span>{{ t('health.widget.version', { version: s.version }) }}</span>
          <i18n-t
            v-if="s.started"
            keypath="health.widget.up_since"
            tag="span"
            class="text-secondary"
            scope="global"
            ><template #at><TimeText :at="s.started" /></template
          ></i18n-t>
        </template>
      </GoToCard>
      <NoteBox v-for="e in s.errors ?? []" :key="e">{{ e }}</NoteBox>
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
.share {
  min-width: 2.25rem;
  text-align: right;
  font-variant-numeric: tabular-nums;
  color: var(--bs-secondary-color);
}
/* the storage rows are a table: fixed columns (size, share, detail) on one line, a row
   without a link keeping the › room, so every column lines up */
.storage-rows :deep(.goto-side) {
  flex-wrap: nowrap;
  max-width: none;
  gap: 0.4rem;
}
.storage-rows .num {
  width: 4.25rem;
  min-width: 0;
}
.storage-rows .share {
  width: 2.5rem;
  min-width: 0;
}
.storage-rows .detail {
  width: 6.25rem;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.storage-rows > :not(.goto-on) :deep(.goto-side) {
  margin-right: calc(1em + 0.4rem);
}
/* a name too long for the narrowest column ends in … (whole on hover) instead of wrapping */
.storage-rows :deep(.goto-title) {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* the rows tint with their piece of the bar (hovered there or here) */
.storage-rows > * {
  transition:
    background-color 0.15s,
    box-shadow 0.15s;
}
.storage-on {
  background-color: var(--bs-tertiary-bg);
  box-shadow: inset 2px 0 0 var(--mg-accent);
}
.storage-sub {
  margin-left: 1rem;
}
.storage-dot {
  display: inline-block;
  width: 0.55rem;
  height: 0.55rem;
  border-radius: 50%;
  margin-right: 0.4rem;
  vertical-align: 0.05rem;
}
@media (prefers-reduced-motion: reduce) {
  .storage-rows > * {
    transition: none;
  }
}
/* a disk's overview (mangal, its other files, free), a quarter of the width under its free
   size: clicked, it's on and the bar below shows the whole disk */
.disk-overview {
  display: flex;
  gap: 1px;
  width: 25%;
  height: 8px;
  padding: 0;
  border: 1px solid var(--bs-border-color);
  border-radius: 4px;
  overflow: hidden;
  background: var(--bs-secondary-bg);
  cursor: pointer;
  opacity: 0.8;
  transition: opacity 0.15s;
}
.disk-overview > span {
  flex-basis: 0;
}
.disk-overview:hover,
.disk-overview-on {
  opacity: 1;
}
/* a ring, not an outline: Bootstrap drops a clicked button's outline */
.disk-overview-on {
  box-shadow:
    0 0 0 1px var(--bs-body-bg),
    0 0 0 3px var(--mg-accent);
}
.disk-mangal {
  min-width: 2px;
  background: var(--mg-meter-fill);
}
.disk-overview.disk-low {
  box-shadow: inset 0 0 0 1px var(--bs-danger);
}
.disk-overview-on.disk-low {
  box-shadow:
    inset 0 0 0 1px var(--bs-danger),
    0 0 0 1px var(--bs-body-bg),
    0 0 0 3px var(--mg-accent);
}
/* a low disk's bar: its free track outlined in red */
.disk-low :deep(.stacked-bar) {
  box-shadow: inset 0 0 0 1px var(--bs-danger);
}
.spark-area {
  transition: opacity 0.15s;
}
.spark-dim {
  opacity: 0.35;
}
.spark {
  display: block;
  width: 100%;
  height: 28px;
  margin-bottom: 0.35rem;
}
</style>
