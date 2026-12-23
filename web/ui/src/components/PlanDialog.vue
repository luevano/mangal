<script setup lang="ts">
import MetadataCard from '@/components/MetadataCard.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import CodeText from '@/components/CodeText.vue'
import { RouterLink } from 'vue-router'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import { change } from '@/api/changes'
import JobProgress from '@/components/JobProgress.vue'
import NoteBox from '@/components/NoteBox.vue'
import ModalShell from '@/components/ModalShell.vue'
import RewritePlan from '@/components/RewritePlan.vue'
import type { MetadataRewrite } from '@/composables/rewriteMetadata'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { planViews } from '@/components/plan/views'

const { t } = useI18n()

const p = usePlan()

const open = computed(() => p.step !== 'idle')
const blocked = computed(() => (p.plan?.blocked?.length ?? 0) > 0)
// how many of the plan's chapters are ticked, when not all of them
const picked = computed(() => (p.spec?.pick?.numbers ?? p.spec?.pick?.paths)?.length)
const canApply = computed(() => {
  // chapters picked in a plan that had nothing to do
  const nothing = p.plan?.nothing && !picked.value
  if (!p.plan || nothing || p.refreshing || picked.value === 0) return false
  if (blocked.value && !(p.plan.forceable && p.force)) return false
  return true
})
const op = computed(() => p.result?.result?.op)
const st = useStatus()
const done = computed(() => p.step === 'done')
const job = computed(() => p.job)
// after the apply the dialog stays as it was, the result on top: what follows it as buttons
const canUndo = computed(
  () => !!op.value && !!p.result?.undo && st.allows('POST /v1/ops/{id}/undo')
)
const hasFooter = computed(
  () =>
    !['done', 'error', 'working'].includes(p.step) ||
    canUndo.value ||
    (!!op.value && st.allows('GET /v1/ops')) ||
    !!p.spec?.next
)
function undo() {
  const o = op.value
  if (o)
    p.open({
      title: t('plan.undo.title', { kind: p.result?.result?.kind ?? t('plan.undo.it'), id: o }),
      verb: t('plan.verb.undo'),
      run: change('POST', `/ops/${o}/undo`)
    })
}
const keepOptions = computed(() => (p.plan && p.spec?.keep?.options(p.plan)) || [])
// a rewrite metadata plan: its own view instead of the lines
const rewrites = computed(() =>
  p.plan?.kind === 'rewrite-metadata'
    ? (p.plan.detail as { Rewrites?: MetadataRewrite[] } | undefined)?.Rewrites
    : undefined
)
// the kind's view of the plan's detail (plan/views.ts); the lines only for a plan without one
const view = computed(() => (p.plan?.detail != null ? planViews[p.plan.kind] : undefined))
const size = computed(() => (rewrites.value ? 'large' : (view.value?.size ?? 'medium')))
</script>

<template>
  <ModalShell
    :title="p.spec?.title ?? ''"
    :open="open"
    :size="size"
    :busy="p.step === 'applying'"
    :dismissable="done || ['error', 'working'].includes(p.step)"
    data-test="plan-dialog"
    @close="p.close()"
  >
    <div v-if="p.step === 'planning'" class="text-secondary">
      <span class="spinner-border spinner-border-sm me-2" />{{ t('common.planning') }}
    </div>

    <!-- a change done by a job: how it goes, the dialog can be closed meanwhile -->
    <div v-if="p.step === 'working'" class="mb-2" data-test="plan-working">
      <div class="small mb-1">
        <span class="spinner-border spinner-border-sm me-2" />{{
          job?.message || t('plan.working')
        }}
      </div>
      <JobProgress :part="job?.part" />
      <div class="small text-secondary mt-1">{{ t('plan.working_help') }}</div>
    </div>

    <!-- the result in place: the plan stays under it, nothing swaps -->
    <Transition name="plan-done">
      <div v-if="done" class="alert alert-success py-2 small" data-test="plan-done">
        <div class="fw-semibold">
          <i class="bi bi-check-circle-fill me-1" /><CodeText
            v-if="p.result?.result?.summary"
            class="first-cap"
            :code="p.result.result.summary_code"
            :args="p.result.result.summary_args"
            :english="p.result.result.summary"
            :refs="p.result.result.summary_refs"
          /><template v-else>{{ t('common.done') }}</template>
        </div>
        <PlanRows v-if="p.result?.result?.lines?.length" class="mt-2 mb-0">
          <PlanRow v-for="(l, i) in p.result.result.lines" :key="i" data-test="plan-done-line">
            <template #title
              ><i
                class="bi me-1"
                :class="
                  l.warn ? 'bi-exclamation-triangle text-warning' : 'bi-check2 text-success'
                " /><CodeText
                :code="l.code"
                :args="l.args"
                :english="l.text"
                :refs="p.result.result.refs"
            /></template>
          </PlanRow>
        </PlanRows>
        <div v-if="p.spec?.next" class="mt-1" data-test="plan-next-hint">
          {{ p.spec.next.hint }}
        </div>
      </div>
    </Transition>

    <NoteBox v-if="p.notice" data-test="plan-notice">{{ p.notice }}</NoteBox>

    <div v-if="p.spec?.compare" class="row g-2 mb-3" data-test="plan-compare">
      <div class="col-md-6">
        <div class="card h-100">
          <div class="card-header py-1 small">{{ t('common.now') }}</div>
          <div class="card-body p-2">
            <MetadataCard
              v-if="p.spec.compare.before"
              :r="p.spec.compare.before"
              :source="p.spec.compare.source"
            />
            <span v-else-if="p.spec.compare.had" class="small text-secondary">{{
              t('plan.compare.gone')
            }}</span>
            <span v-else class="small text-secondary">{{ t('plan.compare.no_id') }}</span>
          </div>
        </div>
      </div>
      <div class="col-md-6">
        <div class="card h-100 border-info">
          <div class="card-header py-1 small">{{ t('common.after') }}</div>
          <div class="card-body p-2">
            <MetadataCard :r="p.spec.compare.after" :source="p.spec.compare.source" />
          </div>
        </div>
      </div>
    </div>
    <template
      v-if="p.plan && ['review', 'applying', 'working', 'confirm', 'done'].includes(p.step)"
    >
      <!-- a view says it all: the summary only without one -->
      <p
        v-if="p.plan.summary && !done && !view && !rewrites"
        class="fw-semibold"
        data-test="plan-summary"
      >
        <CodeText
          :code="p.plan.summary_code"
          :args="p.plan.summary_args"
          :english="p.plan.summary"
          :refs="p.plan.summary_refs"
        />
      </p>
      <p v-if="p.plan.nothing && !picked" class="text-secondary">{{ t('common.nothing_to_do') }}</p>
      <RewritePlan v-if="rewrites" :rewrites="rewrites" />
      <component
        :is="view.component"
        v-else-if="view"
        :detail="p.plan.detail"
        v-bind="view.props"
      />
      <!-- a plan without a detail (why there is nothing to do, an older server) shows its lines as rows -->
      <PlanRows v-else-if="p.plan.lines.length" data-test="plan-lines">
        <PlanRow v-for="(l, i) in p.plan.lines" :key="i" :class="{ 'ps-4': l.startsWith('  ') }">
          <template #title
            ><CodeText
              :code="p.plan.line_codes?.[i]?.code"
              :args="p.plan.line_codes?.[i]?.args"
              :english="l.trim()"
              :refs="p.plan.refs"
          /></template>
        </PlanRow>
      </PlanRows>
      <div v-if="keepOptions.length && !rewrites" class="small my-2" data-test="plan-keep">
        <div>{{ p.spec!.keep!.label }}</div>
        <div v-for="f in keepOptions" :key="f" class="form-check form-check-inline">
          <input
            :id="`plan-keep-${f}`"
            class="form-check-input"
            type="checkbox"
            :checked="p.spec!.keep!.kept.includes(f)"
            :disabled="p.step !== 'review'"
            @change="p.toggleKeep(f)"
          />
          <label class="form-check-label" :for="`plan-keep-${f}`">{{ f }}</label>
        </div>
      </div>
      <template v-if="!done && p.step !== 'working'">
        <NoteBox v-for="(w, i) in p.plan.warnings ?? []" :key="'w' + i" data-test="plan-warning">
          <CodeText
            marked
            :code="p.plan.warning_codes?.[i]?.code"
            :args="p.plan.warning_codes?.[i]?.args"
            :english="w"
            :refs="p.plan.refs"
          />
        </NoteBox>
        <NoteBox
          v-for="(b, i) in p.plan.blocked ?? []"
          :key="'b' + i"
          kind="danger"
          data-test="plan-blocked"
        >
          <CodeText
            marked
            :code="p.plan.blocked_codes?.[i]?.code"
            :args="p.plan.blocked_codes?.[i]?.args"
            :english="b"
            :refs="p.plan.refs"
          />
        </NoteBox>
        <div v-if="p.plan.forceable && blocked" class="form-check mt-2">
          <input id="plan-force" v-model="p.force" class="form-check-input" type="checkbox" />
          <label class="form-check-label" for="plan-force">{{ t('plan.force') }}</label>
        </div>
        <NoteBox v-if="p.plan.irreversible" kind="danger">{{ t('plan.irreversible') }}</NoteBox>
      </template>
    </template>

    <div v-if="p.step === 'confirm'" class="mt-2" data-test="plan-confirm">
      <div class="form-check">
        <input id="plan-confirmed" v-model="p.confirmed" class="form-check-input" type="checkbox" />
        <label class="form-check-label" for="plan-confirmed">
          {{ t('plan.confirm', { word: p.confirmWord }) }}
        </label>
      </div>
    </div>

    <div v-if="p.step === 'error'" class="alert alert-danger" data-test="plan-error">
      {{ p.error }}
    </div>
    <template v-if="hasFooter" #footer="{ cancel }">
      <!-- done: what may follow, grey like every other secondary action; closing is the × -->
      <template v-if="done">
        <button
          v-if="canUndo"
          type="button"
          class="opens btn btn-sm btn-outline-secondary"
          :title="p.result?.undo"
          data-test="plan-undo"
          @click="undo"
        >
          {{ t('common.undo') }}
        </button>
        <RouterLink
          v-if="op && st.allows('GET /v1/ops')"
          class="btn btn-sm btn-outline-secondary"
          :to="{ name: 'ops', query: { op } }"
          data-test="plan-ops"
          @click="p.close()"
          >{{ t('common.operations') }}</RouterLink
        >
        <button
          v-if="p.spec?.next"
          type="button"
          class="opens btn btn-sm btn-outline-secondary"
          data-test="plan-next"
          @click="p.open(p.spec.next.spec)"
        >
          {{ p.spec.next.spec.title }}
        </button>
      </template>
      <template v-else-if="p.step !== 'error'">
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="p.step === 'applying'"
          @click="p.close()"
        >
          {{ cancel }}
        </button>
        <button
          v-if="p.step === 'review' || p.step === 'applying'"
          type="button"
          class="btn"
          :class="p.plan?.irreversible ? 'btn-danger' : 'btn-primary'"
          :disabled="!canApply || p.step === 'applying'"
          data-test="plan-apply"
          @click="p.apply()"
        >
          <span v-if="p.step === 'applying'" class="spinner-border spinner-border-sm me-1" />
          {{ p.spec?.verb || t('common.apply') }}{{ picked ? ` (${picked})` : '' }}
        </button>
        <button
          v-if="p.step === 'confirm'"
          type="button"
          class="btn btn-danger"
          :disabled="!p.confirmed"
          data-test="plan-apply-confirmed"
          @click="p.apply()"
        >
          {{ p.spec?.verb || t('common.apply') }}
        </button>
      </template>
    </template>
  </ModalShell>
</template>

<style scoped>
.first-cap {
  display: inline-block;
}
.first-cap::first-letter {
  text-transform: uppercase;
}
.plan-done-enter-active {
  transition:
    opacity 0.25s ease,
    transform 0.25s ease;
}
.plan-done-enter-from {
  opacity: 0;
  transform: translateY(-0.25rem);
}
</style>
