import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { ApiError, errorMessage } from '@/api/errors'
import type { ApplyFields, ChangeResponse, Job, MetadataResult, Plan } from '@/api/schemas'
import { t } from '@/i18n'
import { useStatus } from './status'
import { useChanges } from './changes'
import { finishedStatuses, useJobs } from './jobs'

// a change to plan and apply: run asks the API with apply false (the plan) or true (with
// the fields: the plan's hash as expect, force, confirm).
export interface PlanSpec {
  title: string
  run: (apply: boolean, fields: ApplyFields) => Promise<ChangeResponse>
  // what the apply button says: the action (Bind, Delete), never a bare Apply
  verb: string
  onApplied?: (res: ChangeResponse) => void
  // the form it was asked from, still open under it (Back returns to it as it was): closed
  // once applied
  close?: () => void
  // a replaced metadata id: what's bound now and what replaces it, side by side above the plan
  // had: it had an id there (before: its card, when the site still has it)
  compare?: { source: string; had: boolean; before?: MetadataResult; after: MetadataResult }
  // a change it may call for, offered once it's applied (never made by itself): what to say and its plan
  next?: { hint: string; spec: PlanSpec }
  // what the plan may keep instead of dropping (a rewrite's fields the new metadata lacks): a
  // checkbox each, unticked by default; ticking one puts it in kept (run sends it) and plans again
  keep?: { label: string; options: (plan: Plan) => string[]; kept: string[] }
  // the request body's choices the plan's view may change (which version takes over a
  // deleted chapter): the same object run sends, choose sets them and plans again
  choice?: Record<string, unknown>
  // the chapters ticked in the plan's view, every one without: the same object
  // run reads when it applies, never planned again
  pick?: ChapterPick
  // the same plan with the provider's chapter list asked of its site again (its view's refresh)
  again?: (provider: string) => Promise<ChangeResponse>
}
export interface ChapterPick {
  numbers?: number[]
  // the same with their volume, v<volume>:<number> (v0 without one): the library may have a
  // number in two volumes
  positions?: string[]
  // the numbers named as the other provider does, absent when each keeps the plan's name
  titles?: number[]
  // the downloads a retitle names as the other provider does, absent for the plan's
  paths?: string[]
}

export type PlanStep =
  'idle' | 'planning' | 'review' | 'applying' | 'working' | 'confirm' | 'done' | 'error'

// the plan dialog: every destructive change of the web UI goes through it, like the TUI's
// confirm. Plan → review (lines, warnings, blocked) → apply with expect; a changed plan
// (409 plan_changed) comes back for review, a needed confirm (428) asks for it, a missing
// login or permission asks to log in.
export const usePlan = defineStore('plan', () => {
  const spec = ref<PlanSpec>()
  const step = ref<PlanStep>('idle')
  const plan = ref<Plan>()
  const result = ref<ChangeResponse>()
  const error = ref('')
  const notice = ref('')
  const force = ref(false)
  const confirmWord = ref('')
  const confirmed = ref(false)
  // the provider asked again
  const refreshing = ref('')

  // the job doing the change, while it's followed here
  const queued = ref<Job>()
  const job = computed(
    () => queued.value && (useJobs().list.find((j) => j.id === queued.value!.id) ?? queued.value)
  )
  watch(
    () => job.value?.status,
    (status) => {
      if (step.value !== 'working' || !status || !finishedStatuses.includes(status)) return
      const j = job.value!
      if (status === 'done') {
        result.value = {
          applied: true,
          // the plan's own summary, which knows its manga, when the job says the same
          result:
            plan.value && plan.value.summary === j.message
              ? {
                  kind: plan.value.kind,
                  summary: plan.value.summary,
                  summary_code: plan.value.summary_code,
                  summary_args: plan.value.summary_args,
                  summary_refs: plan.value.summary_refs
                }
              : { kind: plan.value?.kind ?? '', summary: j.message || j.title }
        }
        step.value = 'done'
        useChanges().bump()
      } else {
        error.value = j.error || t('plan.stopped')
        step.value = 'error'
      }
    }
  )

  // the events say how it goes; read again too, for a stream that dropped
  watch(step, (now, _, onCleanup) => {
    if (now !== 'working') return
    const timer = setInterval(() => useJobs().load(), 3000)
    onCleanup(() => clearInterval(timer))
  })

  function reset() {
    queued.value = undefined
    plan.value = undefined
    result.value = undefined
    error.value = ''
    notice.value = ''
    force.value = false
    confirmWord.value = ''
    confirmed.value = false
    refreshing.value = ''
  }

  async function withLogin<T>(fn: () => Promise<T>): Promise<T> {
    try {
      return await fn()
    } catch (e) {
      if (e instanceof ApiError && e.needsLogin) {
        if (await useStatus().askLogin(e.message)) return await fn()
      }
      throw e
    }
  }

  // each open and close: a plan's answer after the next one is nobody's
  let round = 0
  async function open(s: PlanSpec) {
    const mine = ++round
    reset()
    spec.value = s
    step.value = 'planning'
    try {
      const res = await withLogin(() => s.run(false, {}))
      if (mine !== round) return
      plan.value = res.plan
      step.value = 'review'
    } catch (e) {
      if (mine !== round) return
      error.value = errorMessage(e)
      step.value = 'error'
    }
  }

  // the same change planned again (its keep changed), the plan in view until the new one comes
  async function replan() {
    const s = spec.value
    if (!s) return
    const mine = ++round
    try {
      const res = await withLogin(() => s.run(false, {}))
      if (mine !== round) return
      plan.value = res.plan
      notice.value = ''
    } catch (e) {
      if (mine !== round) return
      error.value = errorMessage(e)
      step.value = 'error'
    }
  }

  // a failed refresh keeps the plan in view
  async function refresh(provider: string) {
    const again = spec.value?.again
    if (!again || step.value !== 'review' || refreshing.value) return
    const mine = ++round
    refreshing.value = provider
    try {
      const res = await withLogin(() => again(provider))
      if (mine !== round) return
      plan.value = res.plan
      notice.value = ''
    } catch (e) {
      if (mine === round) notice.value = errorMessage(e)
    } finally {
      if (mine === round) refreshing.value = ''
    }
  }

  function toggleKeep(name: string) {
    const k = spec.value?.keep
    if (!k) return
    const i = k.kept.indexOf(name)
    if (i < 0) k.kept.push(name)
    else k.kept.splice(i, 1)
    return replan()
  }

  function choose(values: Record<string, unknown>) {
    const c = spec.value?.choice
    if (!c || step.value !== 'review') return
    Object.assign(c, values)
    return replan()
  }

  async function apply() {
    const s = spec.value
    const p = plan.value
    if (!s || !p) return
    const fields: ApplyFields = { expect: p.hash }
    if (force.value) fields.force = true
    if (confirmWord.value && confirmed.value) fields.confirm = confirmWord.value
    step.value = 'applying'
    notice.value = ''
    try {
      const res = await withLogin(() => s.run(true, fields))
      result.value = res
      step.value = res.job ? 'working' : 'done'
      useChanges().bump()
      s.close?.()
      s.onApplied?.(res)
      // last: a job that ended already is seen as over
      if (res.job && step.value === 'working') queued.value = res.job
    } catch (e) {
      if (e instanceof ApiError && e.code === 'plan_changed' && e.plan) {
        plan.value = e.plan
        force.value = false
        notice.value = t('plan.changed')
        step.value = 'review'
        return
      }
      if (e instanceof ApiError && e.code === 'confirm_required') {
        confirmWord.value = e.confirm ?? ''
        confirmed.value = false
        notice.value = e.message
        step.value = 'confirm'
        return
      }
      if (e instanceof ApiError && e.code === 'busy') {
        notice.value = t('app.busy_retry', { message: e.message })
        step.value = 'review'
        return
      }
      error.value = errorMessage(e)
      step.value = 'error'
    }
  }

  function close() {
    round++
    step.value = 'idle'
    spec.value = undefined
    reset()
  }

  return {
    spec,
    step,
    plan,
    result,
    error,
    notice,
    force,
    confirmWord,
    confirmed,
    refreshing,
    job,
    refresh,
    open,
    apply,
    close,
    toggleKeep,
    choose
  }
})
