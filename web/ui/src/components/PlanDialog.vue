<script setup lang="ts">
import MetadataCard from '@/components/MetadataCard.vue'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { usePlan } from '@/stores/plan'
import ModalShell from '@/components/ModalShell.vue'
import RewritePlan from '@/components/RewritePlan.vue'
import type { MetadataRewrite } from '@/composables/rewriteMetadata'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { planViews } from '@/components/plan/views'

const p = usePlan()

const open = computed(() => p.step !== 'idle')
const blocked = computed(() => (p.plan?.blocked?.length ?? 0) > 0)
const canApply = computed(() => {
  if (!p.plan || p.plan.nothing) return false
  if (blocked.value && !(p.plan.forceable && p.force)) return false
  return true
})
const op = computed(() => p.result?.result?.op)
const keepOptions = computed(() => (p.plan && p.spec?.keep?.options(p.plan)) || [])
// a rewrite metadata plan: its own view instead of the lines
const rewrites = computed(() => (p.plan?.kind === 'rewrite-metadata' ? (p.plan.detail as { Rewrites?: MetadataRewrite[] } | undefined)?.Rewrites : undefined))
// the kind's view of the plan's detail (plan/views.ts); the lines only for a plan without one
const view = computed(() => (p.plan?.detail != null ? planViews[p.plan.kind] : undefined))
const size = computed(() => (rewrites.value ? 'xl' : (view.value?.size ?? 'lg')))
</script>

<template>
  <ModalShell :title="p.spec?.title ?? ''" :open="open" :size="size" data-test="plan-dialog" @close="p.close()">
          <div v-if="p.step === 'planning'" class="text-secondary">
            <span class="spinner-border spinner-border-sm me-2" />Planning…
          </div>

          <div v-if="p.notice" class="alert alert-warning py-2" data-test="plan-notice">{{ p.notice }}</div>

          <div v-if="p.spec?.compare" class="row g-2 mb-3" data-test="plan-compare">
            <div class="col-md-6">
              <div class="card h-100">
                <div class="card-header py-1 small">Now</div>
                <div class="card-body p-2">
                  <MetadataCard v-if="p.spec.compare.before" :r="p.spec.compare.before" :source="p.spec.compare.source" />
                  <span v-else-if="p.spec.compare.had" class="small text-secondary">Not found on the site any more.</span>
                  <span v-else class="small text-secondary">No id there yet.</span>
                </div>
              </div>
            </div>
            <div class="col-md-6">
              <div class="card h-100 border-info">
                <div class="card-header py-1 small">After</div>
                <div class="card-body p-2"><MetadataCard :r="p.spec.compare.after" :source="p.spec.compare.source" /></div>
              </div>
            </div>
          </div>
          <template v-if="p.plan && ['review', 'applying', 'confirm'].includes(p.step)">
            <p v-if="p.plan.summary" class="fw-semibold" data-test="plan-summary">{{ p.plan.summary }}</p>
            <p v-if="p.plan.nothing" class="text-secondary">Nothing to do.</p>
            <RewritePlan v-if="rewrites" :rewrites="rewrites" />
            <component :is="view.component" v-else-if="view" :detail="p.plan.detail" v-bind="view.props" />
            <!-- a plan without a detail (why there is nothing to do, an older server) shows its lines as rows -->
            <PlanRows v-else-if="p.plan.lines.length" data-test="plan-lines">
              <PlanRow v-for="(l, i) in p.plan.lines" :key="i" :title="l.trim()" :class="{ 'ps-4': l.startsWith('  ') }" />
            </PlanRows>
            <div v-if="keepOptions.length && !rewrites" class="small my-2" data-test="plan-keep">
              <div>{{ p.spec!.keep!.label }}</div>
              <div v-for="f in keepOptions" :key="f" class="form-check form-check-inline">
                <input :id="`plan-keep-${f}`" class="form-check-input" type="checkbox" :checked="p.spec!.keep!.kept.includes(f)" :disabled="p.step !== 'review'" @change="p.toggleKeep(f)" />
                <label class="form-check-label" :for="`plan-keep-${f}`">{{ f }}</label>
              </div>
            </div>
            <div v-for="(w, i) in p.plan.warnings ?? []" :key="'w' + i" class="alert alert-warning py-1 my-1 small">
              {{ w }}
            </div>
            <div v-for="(b, i) in p.plan.blocked ?? []" :key="'b' + i" class="alert alert-danger py-1 my-1 small">
              {{ b }}
            </div>
            <div v-if="p.plan.forceable && blocked" class="form-check mt-2">
              <input id="plan-force" v-model="p.force" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="plan-force">Force it (loses what's blocked)</label>
            </div>
            <div v-if="p.plan.irreversible" class="alert alert-danger py-1 my-2 small">
              This can't be undone.
            </div>
          </template>

          <div v-if="p.step === 'confirm'" class="mt-2" data-test="plan-confirm">
            <div class="form-check">
              <input id="plan-confirmed" v-model="p.confirmed" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="plan-confirmed">
                I understand, go ahead ({{ p.confirmWord }})
              </label>
            </div>
          </div>

          <div v-if="p.step === 'done'" data-test="plan-done">
            <p class="text-success fw-semibold">{{ p.result?.result?.summary || 'Done.' }}</p>
            <PlanRows v-if="p.result?.result?.lines?.length">
              <PlanRow v-for="(l, i) in p.result.result.lines" :key="i" data-test="plan-done-line">
                <template #title><i class="bi me-1" :class="l.warn ? 'bi-exclamation-triangle text-warning' : 'bi-check2 text-success'" />{{ l.text }}</template>
              </PlanRow>
            </PlanRows>
            <p v-if="p.result?.undo" class="small text-secondary mb-0" data-test="plan-undo">
              Undo: {{ p.result.undo }}
              <RouterLink v-if="op" :to="{ name: 'ops', query: { op } }" @click="p.close()">(operations)</RouterLink>
            </p>
            <p v-if="p.spec?.next" class="small mt-2 mb-0" data-test="plan-next">
              {{ p.spec.next.hint }}
              <a href="#" @click.prevent="p.open(p.spec.next.spec)">{{ p.spec.next.spec.title }}</a>
            </p>
          </div>

          <div v-if="p.step === 'error'" class="alert alert-danger" data-test="plan-error">{{ p.error }}</div>
    <template #footer>
          <button type="button" class="btn btn-secondary" @click="p.close()">
            {{ p.step === 'done' || p.step === 'error' ? 'Close' : 'Cancel' }}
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
            {{ p.spec?.verb || 'Apply' }}
          </button>
          <button
            v-if="p.step === 'confirm'"
            type="button"
            class="btn btn-danger"
            :disabled="!p.confirmed"
            data-test="plan-apply-confirmed"
            @click="p.apply()"
          >
            {{ p.spec?.verb || 'Apply' }}
          </button>
    </template>
  </ModalShell>
</template>
