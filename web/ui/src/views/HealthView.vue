<script setup lang="ts">
import { tCode } from '@/i18n'
import { useI18n } from 'vue-i18n'
import FilterBox from '@/components/FilterBox.vue'
import { useTable } from '@/composables/useTable'
import { useQueryRef } from '@/composables/useQueryRef'
import { scanLibrary } from '@/composables/scan'
import MangaChoices from '@/components/MangaChoices.vue'
import { computed, ref } from 'vue'
import client, { ok, fetchJSON } from '@/api/client'
import { change } from '@/api/changes'
import type {
  HealthFinding,
  HealthJob,
  HealthReport,
  HealthStatus,
  LibraryManga,
  MetadataResult
} from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import HealthFindingCard from '@/components/HealthFindingCard.vue'
import HealthWidgets from '@/components/HealthWidgets.vue'
import LoadState from '@/components/LoadState.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import PagerNav from '@/components/PagerNav.vue'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { usePager } from '@/composables/usePager'
import { sourceNames } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { usePlan } from '@/stores/plan'

const i18n = useI18n()

crumbs(() => [{ title: i18n.t('health.page.title') }])
const changes = useChanges()
const plan = usePlan()
const action = useAction()
const all = ref(false)
const network = ref<HealthReport>()
const job = ref<HealthJob>()

const offline = useLoad(
  () =>
    ok(
      client.GET('/v1/health', { params: { query: { all: all.value || undefined } } })
    ) as Promise<HealthReport>,
  [all, () => changes.version]
)

const status = useLoad(
  () => ok(client.GET('/v1/health/status')) as Promise<HealthStatus>,
  [() => changes.version]
)

const report = computed(() => network.value ?? offline.data.value)
// the text filter (subject, message, check, key: a notification's finding) and the funnel's (severity, check) in the query
const q = useQueryRef('q')
const shown = computed(() => {
  const t = q.value.toLowerCase()
  return (report.value?.findings ?? []).filter(
    (f) =>
      !t ||
      [f.subject.name ?? '', tCode(f.message_code, f.message_args, f.message), f.check, f.key].some(
        (x) => x.toLowerCase().includes(t)
      )
  )
})
const table = useTable(shown, {
  severity: { filter: (f) => f.severity, all: () => ['error', 'warning', 'info'] },
  category: { filter: (f) => f.category },
  check: { filter: (f) => f.check }
})
const findings = table.rows
const pager = usePager(findings, 100)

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

// the fix of a finding, as the TUI's x: some kinds ask first (which manga stays, scan or
// forget, which id), the rest go to the plan dialog (its plan is the confirm)
const merging = ref<{ f: HealthFinding; mangas: LibraryManga[]; keep: number }>()
const forgetting = ref<HealthFinding>()
const picking = ref<HealthFinding>()

async function fix(f: HealthFinding, choice?: string) {
  const a = f.fix.action
  switch (a?.kind) {
    case 'scan':
      scan()
      return
    case 'forget':
      forgetting.value = f
      return
    case 'merge': {
      const ids = a.mangas ?? []
      const mangas = (
        await Promise.all(
          ids.map((id) =>
            ok(client.GET('/v1/library/mangas/{id}', { params: { path: { id } } })).then(
              (d) => d.manga,
              () => undefined
            )
          )
        )
      ).filter((m): m is LibraryManga => !!m)
      if (mangas.length < 2) {
        planFix(f)
        return
      }
      const keep = Number(choice ?? mangas[0]!.id)
      merging.value = { f, mangas, keep: mangas.some((m) => m.id === keep) ? keep : mangas[0]!.id }
      return
    }
    case 'pick':
      if (!choice) {
        picking.value = f
        return
      }
  }
  planFix(f, choice)
}

function merge() {
  const m = merging.value
  if (!m) return
  merging.value = undefined
  const keep = m.mangas.find((x) => x.id === m.keep)
  const other = m.mangas.find((x) => x.id !== m.keep)
  planFix(
    m.f,
    String(m.keep),
    i18n.t('health.page.merge_title', {
      other: other?.title ?? i18n.t('health.page.the_other'),
      keep: keep?.title ?? m.keep
    })
  )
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
  picking.value = undefined
  const manga = f?.fix.action?.manga ?? f?.subject.id
  if (!manga) return
  plan.open({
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
  const body = undo
    ? { undismiss: [f.key], network: !!network.value }
    : { dismiss: [f.key], network: !!network.value }
  action
    .run(
      () => ok(client.POST('/v1/health/dismiss', { body })),
      i18n.t(undo ? 'health.page.brought_back' : 'health.page.dismissed')
    )
    .then(() => {
      offline.load()
      if (network.value) runNetwork()
    })
}

async function poll(id: number) {
  for (;;) {
    const j = await ok(client.GET('/v1/health/jobs/{id}', { params: { path: { id } } }))
    job.value = j
    if (!j.running) {
      if (j.report) network.value = j.report
      return
    }
    await new Promise((r) => setTimeout(r, 1500))
  }
}

function runNetwork() {
  action.run(async () => {
    const { status, data } = await fetchJSON<HealthJob | HealthReport>(
      `/api/v1/health?network=true${all.value ? '&all=true' : ''}`
    )
    if (status === 202) await poll((data as HealthJob).id)
    else network.value = data as HealthReport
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
            { col: 'check', title: i18n.t('health.page.check') }
          ]"
        />
        <div v-if="report" class="d-flex flex-wrap gap-1" data-test="health-counts">
          <span
            class="badge text-bg-danger"
            :title="i18n.t('health.page.errors', { n: report.counts.error ?? 0 })"
            ><i class="bi bi-x-octagon me-1" />{{ report.counts.error ?? 0 }}</span
          >
          <span
            class="badge text-bg-warning"
            :title="i18n.t('health.page.warnings', { n: report.counts.warning ?? 0 })"
            ><i class="bi bi-exclamation-triangle me-1" />{{ report.counts.warning ?? 0 }}</span
          >
          <span
            class="badge text-bg-info"
            :title="i18n.t('health.page.info', { n: report.counts.info ?? 0 })"
            ><i class="bi bi-info-circle me-1" />{{ report.counts.info ?? 0 }}</span
          >
          <span
            v-if="report.dismissed"
            class="badge text-bg-secondary"
            :title="i18n.t('health.page.dismissed_n', { n: report.dismissed })"
            ><i class="bi bi-eye-slash me-1" />{{ report.dismissed }}</span
          >
          <span
            v-if="report.network"
            class="badge text-bg-primary"
            :title="i18n.t('health.page.with_network')"
            ><i class="bi bi-globe"
          /></span>
        </div>
        <div class="d-flex flex-wrap gap-2 align-items-center ms-auto">
          <div class="form-check form-switch mb-0">
            <input id="hall" v-model="all" class="form-check-input" type="checkbox" />
            <label class="form-check-label small" for="hall">{{
              i18n.t('health.page.dismissed_too')
            }}</label>
          </div>
          <button
            class="btn btn-sm btn-outline-primary"
            :disabled="action.busy.value"
            @click="runNetwork"
          >
            <span v-if="job?.running" class="spinner-border spinner-border-sm me-1" />{{
              i18n.t('health.page.network_checks')
            }}
          </button>
          <button
            v-if="network"
            class="btn btn-sm btn-outline-secondary"
            @click="network = undefined"
          >
            {{ i18n.t('health.page.offline_only') }}
          </button>
        </div>
      </div>
      <p v-if="job?.running" class="small text-secondary">{{ job.status }}</p>
      <LoadState :loading="offline.loading.value && !report" :error="offline.error.value" />
      <template v-if="report">
        <div v-for="e in report.errors ?? []" :key="e" class="alert alert-warning py-1 small">
          {{ e }}
        </div>
        <LoadState :empty="!findings.length" :empty-text="i18n.t('health.page.nothing_to_fix')" />
        <HealthFindingCard
          v-for="f in pager.items.value"
          :key="f.key"
          :finding="f"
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
        :report="offline.data.value"
      />
    </aside>
  </div>

  <FormModal
    :title="i18n.t('health.page.merge_which')"
    :open="!!merging"
    :submit-text="i18n.t('health.page.plan')"
    size="lg"
    @close="merging = undefined"
    @submit="merge"
  >
    <p class="small text-secondary">{{ i18n.t('health.page.merge_other') }}</p>
    <MangaChoices
      v-if="merging"
      v-model="merging.keep"
      :mangas="merging.mangas"
      :suggested="merging.mangas[0]?.id"
      data-test="merge-choices"
    />
    <p v-if="(merging?.mangas.length ?? 0) > 2" class="small text-secondary mt-2 mb-0">
      {{ i18n.t('health.page.merge_more', { n: merging?.mangas.length ?? 0 }) }}
    </p>
  </FormModal>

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
