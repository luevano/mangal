<script setup lang="ts">
import { tCode } from '@/i18n'
import { useI18n } from 'vue-i18n'
import FilterBox from '@/components/FilterBox.vue'
import { useTable } from '@/composables/useTable'
import { useQueryRef } from '@/composables/useQueryRef'
import { scanLibrary } from '@/composables/scan'
import { computed, ref, watch } from 'vue'
import client, { ok, fetchJSON } from '@/api/client'
import { change } from '@/api/changes'
import TimeText from '@/components/TimeText.vue'
import type {
  HealthFinding,
  HealthJob,
  HealthReport,
  HealthStatus,
  MetadataResult
} from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import HealthFindingCard from '@/components/HealthFindingCard.vue'
import HealthWidgets from '@/components/HealthWidgets.vue'
import LoadState from '@/components/LoadState.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import PagerNav from '@/components/PagerNav.vue'
import NoteBox from '@/components/NoteBox.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { usePager } from '@/composables/usePager'
import { sourceNames } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

const i18n = useI18n()

crumbs(() => [{ title: i18n.t('health.page.title') }])
const changes = useChanges()
const plan = usePlan()
const st = useStatus()
const action = useAction()
const all = ref(false)
// without what the last network checks found
const offlineOnly = ref(false)
const job = ref<HealthJob>()

const loaded = useLoad(
  () =>
    ok(
      client.GET('/v1/health', {
        params: { query: { all: all.value || undefined, offline: offlineOnly.value || undefined } }
      })
    ) as Promise<HealthReport>,
  // a watch changing is no library change: the header's count follows it
  [
    all,
    offlineOnly,
    () => changes.version,
    () => `${st.status?.health?.errors} ${st.status?.health?.warnings}`
  ]
)

const status = useLoad(
  () => ok(client.GET('/v1/health/status')) as Promise<HealthStatus>,
  [() => changes.version]
)

const report = loaded.data
// the text filter (subject, message, check, key: a notification's finding) and the funnel's (severity, check) in the query
const q = useQueryRef('q')
// only the findings that name a library manga (the library's badges lead here)
const manga = useQueryRef('manga')
const mangaRef = (f: HealthFinding) =>
  [f, ...(f.items ?? [])].flatMap((x) => x.refs ?? []).find((r) => String(r.id) === manga.value)
const mangaTitle = computed(
  () => (report.value?.findings ?? []).map(mangaRef).find(Boolean)?.title ?? `#${manga.value}`
)
// the manga's own counts when only its findings show, else the whole report's
const counts = computed(() => {
  const r = report.value
  if (!r || !manga.value) return { ...r?.counts, dismissed: r?.dismissed }
  const own = r.findings.filter(mangaRef)
  const n = (s: string) => own.filter((f) => !f.dismissed && f.severity === s).length
  return {
    error: n('error'),
    warning: n('warning'),
    info: n('info'),
    dismissed: own.filter((f) => f.dismissed).length
  }
})
const match = (f: HealthFinding) => {
  if (manga.value && !mangaRef(f)) return false
  const t = q.value.toLowerCase()
  return (
    !t ||
    [f.subject.name ?? '', tCode(f.message_code, f.message_args, f.message), f.check, f.key].some(
      (x) => x.toLowerCase().includes(t)
    )
  )
}
const severities = ['error', 'warning', 'info']
const table = useTable(
  computed(() => report.value?.findings),
  {
    severity: { filter: (f) => f.severity, all: () => severities },
    state: {
      filter: (f) => (f.dismissed ? 'dismissed' : 'open'),
      label: (v) => i18n.t(`health.page.state.${v}`)
    },
    category: { filter: (f) => f.category },
    check: { filter: (f) => f.check }
  },
  '',
  false,
  '',
  match
)
const findings = table.rows
// the counts are filters: only the errors, ..., only the dismissed; again for all
const badges = computed(() =>
  [
    { id: 'error', color: 'danger', icon: 'x-octagon', n: counts.value.error, key: 'errors' },
    {
      id: 'warning',
      color: 'warning',
      icon: 'exclamation-triangle',
      n: counts.value.warning,
      key: 'warnings'
    },
    { id: 'info', color: 'info', icon: 'info-circle', n: counts.value.info, key: 'info' },
    {
      id: 'dismissed',
      color: 'secondary',
      icon: 'eye-slash',
      n: counts.value.dismissed,
      key: 'dismissed_n'
    }
  ].filter((b) => b.id !== 'dismissed' || b.n)
)
const only = computed(() => {
  if (table.hidden('state').includes('open')) return 'dismissed'
  const shown = severities.filter((s) => !table.hidden('severity').includes(s))
  return shown.length === 1 ? shown[0] : undefined
})
function show(id?: string) {
  if (only.value === 'dismissed') all.value = false
  if (id === only.value) id = undefined
  const dismissed = id === 'dismissed'
  table.setHidden('state', id ? [dismissed ? 'open' : 'dismissed'] : [])
  table.setHidden('severity', id && !dismissed ? severities.filter((s) => s !== id) : [])
}
// the dismissed ones only come when asked for, also when the address says so
watch(
  () => only.value === 'dismissed',
  (on) => on && (all.value = true),
  { immediate: true }
)
const pager = usePager(findings, 100)

// the duplicates its merge findings are about (the cards are the duplicates page's)
const duplicates = useLoad(
  () =>
    report.value?.findings.some((f) => f.fix.action?.kind === 'merge')
      ? ok(client.GET('/v1/library/duplicates'))
      : Promise.resolve(undefined),
  [() => report.value]
)
const duplicateOf = (f: HealthFinding) =>
  f.fix.action?.kind === 'merge'
    ? duplicates.data.value?.find(
        (d) =>
          d.id === f.message_args?.id && (sourceNames[d.source] ?? d.source) === f.message_args.site
      )
    : undefined

function planFix(f: HealthFinding, choice?: string, title?: string) {
  plan.open({
    title:
      title ?? i18n.t('health.page.fix_title', { check: f.check, title: f.subject.name ?? '' }),
    verb: i18n.t('plan.verb.fix'),
    run: change('POST', '/health/fix', choice ? { key: f.key, choice } : { key: f.key })
  })
}

function scan() {
  scanLibrary(action)
}

// the fix of a finding, as the TUI's x: some kinds ask first (scan or
// forget, which id), the rest go to the plan dialog (its plan is the confirm)
const forgetting = ref<HealthFinding>()
const picking = ref<HealthFinding>()

function fix(f: HealthFinding, choice?: string) {
  const a = f.fix.action
  switch (a?.kind) {
    case 'scan':
      scan()
      return
    case 'forget':
      forgetting.value = f
      return
    case 'pick':
      if (!choice) {
        picking.value = f
        return
      }
  }
  planFix(f, choice)
}

function forget() {
  const f = forgetting.value
  forgetting.value = undefined
  if (f) planFix(f, undefined, i18n.t('health.page.forget_title', { title: f.subject.name ?? '' }))
}

function scanInstead() {
  forgetting.value = undefined
  scan()
}

// a pick's id from the metadata search: the binding's plan
function picked(r: MetadataResult) {
  const f = picking.value
  const manga = f?.fix.action?.manga ?? f?.subject.id
  if (!manga) return
  plan.open({
    close: () => (picking.value = undefined),
    title: i18n.t('health.page.bind_title', {
      title: f?.subject.name ?? '',
      site: sourceNames[r.source] ?? r.source,
      id: r.id
    }),
    verb: i18n.t('plan.verb.bind'),
    run: change('POST', '/library/links', { manga, links: { [r.source]: r.id } })
  })
}

function dismiss(f: HealthFinding, undo = false) {
  const body = undo ? { undismiss: [f.key] } : { dismiss: [f.key] }
  action
    .run(
      () => ok(client.POST('/v1/health/dismiss', { body })),
      i18n.t(undo ? 'health.page.brought_back' : 'health.page.dismissed')
    )
    .then(() => Promise.all([loaded.load(), st.refresh()]))
}

async function poll(id: number) {
  for (;;) {
    const j = await ok(client.GET('/v1/health/jobs/{id}', { params: { path: { id } } }))
    job.value = j
    if (!j.running) {
      if (j.error) throw new Error(j.error)
      offlineOnly.value = false
      await Promise.all([loaded.load(), st.refresh()])
      return
    }
    await new Promise((r) => setTimeout(r, 1500))
  }
}

function runNetwork() {
  action.run(async () => {
    const { data } = await fetchJSON<HealthJob>('/api/v1/health?network=true')
    await poll(data.id)
  })
}
</script>

<template>
  <div class="health-layout">
    <div class="health-main">
      <!-- one row: the filters, the counts, then the page's buttons on the right; wraps when narrow -->
      <div class="d-flex flex-wrap gap-2 align-items-center mb-3" data-test="health-toolbar">
        <FilterBox
          v-model="q"
          class="health-filter"
          :fields="i18n.t('health.page.filter_fields')"
          :table="table"
          :cols="[
            { col: 'category', title: i18n.t('health.page.category') },
            { col: 'severity', title: i18n.t('health.page.severity') },
            { col: 'check', title: i18n.t('health.page.check') },
            { col: 'state', title: i18n.t('health.page.state_title') }
          ]"
          @clear="all = false"
        />
        <button
          v-if="manga"
          type="button"
          class="badge text-bg-primary border-0 text-truncate health-manga"
          :title="i18n.t('health.page.every_manga')"
          data-test="health-manga"
          @click="manga = ''"
        >
          {{ mangaTitle }} <i class="bi bi-x-lg" />
        </button>
        <div v-if="report" class="d-flex flex-wrap gap-1" data-test="health-counts">
          <button
            v-for="b in badges"
            :key="b.id"
            type="button"
            class="badge border-0"
            :class="[`text-bg-${b.color}`, { 'opacity-50': only && only !== b.id }]"
            :aria-pressed="only === b.id"
            :title="i18n.t(`health.page.${b.key}`, { n: b.n ?? 0 })"
            :data-test="`count-${b.id}`"
            @click="show(b.id)"
          >
            <i class="bi me-1" :class="`bi-${b.icon}`" />{{ b.n ?? 0 }}
          </button>
          <button
            v-if="only"
            type="button"
            class="badge text-bg-light border"
            data-test="count-clear"
            @click="show()"
          >
            <i class="bi bi-x-lg me-1" />{{ i18n.t('health.page.clear_filter') }}
          </button>
        </div>
        <div class="d-flex flex-wrap gap-2 align-items-center ms-auto">
          <div class="form-check form-switch mb-0">
            <input id="hall" v-model="all" class="form-check-input" type="checkbox" />
            <label class="form-check-label small" for="hall">{{
              i18n.t('health.page.dismissed_too')
            }}</label>
          </div>
          <div class="form-check form-switch mb-0">
            <input id="hoffline" v-model="offlineOnly" class="form-check-input" type="checkbox" />
            <label class="form-check-label small" for="hoffline">{{
              i18n.t('health.page.offline_only')
            }}</label>
          </div>
          <span
            v-if="report && !offlineOnly"
            class="small text-secondary"
            data-test="network-checked"
            :title="i18n.t('health.page.network_checked_tip')"
          >
            <i class="bi bi-globe me-1" />
            <template v-if="report.network_checked"
              >{{ i18n.t('health.page.network_checked') }}
              <TimeText :at="report.network_checked" mode="ago"
            /></template>
            <template v-else>{{ i18n.t('health.page.network_never') }}</template>
          </span>
          <button
            class="btn btn-sm btn-outline-primary"
            :disabled="action.busy.value"
            @click="runNetwork"
          >
            <span v-if="job?.running" class="spinner-border spinner-border-sm me-1" />{{
              i18n.t('health.page.network_checks')
            }}
          </button>
        </div>
      </div>
      <p v-if="job?.running" class="small text-secondary">{{ job.status }}</p>
      <LoadState :loading="loaded.loading.value && !report" :error="loaded.error.value" />
      <template v-if="report">
        <NoteBox v-for="e in report.errors ?? []" :key="e">{{ e }}</NoteBox>
        <LoadState :empty="!findings.length" :empty-text="i18n.t('health.page.nothing_to_fix')" />
        <HealthFindingCard
          v-for="f in pager.items.value"
          :key="f.key"
          :finding="f"
          :duplicate="duplicateOf(f)"
          @fix="fix"
          @dismiss="dismiss"
        />
        <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
      </template>
    </div>
    <aside class="health-side">
      <HealthWidgets
        :status="status.data.value"
        :loading="status.loading.value"
        :error="status.error.value"
        :report="report"
      />
    </aside>
  </div>

  <FormModal
    :title="i18n.t('health.page.library_manga')"
    :open="!!forgetting"
    :submit-text="i18n.t('health.page.forget_it')"
    @close="forgetting = undefined"
    @submit="forget"
  >
    <p>
      {{ forgetting?.subject.name }}:
      {{
        forgetting && tCode(forgetting.message_code, forgetting.message_args, forgetting.message)
      }}
    </p>
    <p class="small text-secondary mb-2">
      {{ i18n.t('health.page.scan_or_forget') }}
    </p>
    <button
      type="button"
      class="btn btn-sm btn-outline-primary"
      data-test="scan-instead"
      @click="scanInstead"
    >
      {{ i18n.t('health.step.scan') }}
    </button>
  </FormModal>

  <MetadataPicker
    :open="!!picking"
    :title="i18n.t('health.page.bind', { title: picking?.subject.name ?? '' })"
    :query="picking?.subject.name"
    :source="picking?.fix.action?.source"
    :sources="picking?.fix.action?.source ? [picking.fix.action.source] : undefined"
    @close="picking = undefined"
    @pick="picked"
  />
</template>

<style scoped>
.health-manga {
  max-width: 16rem;
}
/* the filter gives way first, so the row stays one row as long as it can */
.health-filter {
  width: auto;
  flex: 1 1 8rem;
  max-width: 22rem;
}
/* the findings take ~70% of a wide window, the status widgets the rest; one column below */
.health-layout {
  display: grid;
  gap: 1.5rem;
  grid-template-columns: minmax(0, 1fr);
}
@media (min-width: 1200px) {
  .health-layout {
    grid-template-columns: minmax(0, 7fr) minmax(18rem, 3fr);
  }
}
</style>
