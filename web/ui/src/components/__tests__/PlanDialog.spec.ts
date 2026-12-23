import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import PlanDialog from '../PlanDialog.vue'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import type { ChangeResponse } from '@/api/schemas'

const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/', component: { template: '<div/>' } },
    { path: '/ops', name: 'ops', component: { template: '<div/>' } }
  ]
})

describe('PlanDialog', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('shows the plan; a blocked one applies only forced', async () => {
    const p = usePlan()
    await p.open({
      title: 'Undo merge #3',
      verb: 'Apply',
      run: async (apply): Promise<ChangeResponse> =>
        apply
          ? {
              applied: true,
              result: { kind: 'undo', op: 4, summary: 'undone' },
              undo: 'mangal library undo 4'
            }
          : {
              applied: false,
              plan: {
                kind: 'undo',
                summary: 'undo merge',
                lines: ['restore 5'],
                warnings: ['careful'],
                blocked: ['op 5 came after'],
                forceable: true,
                hash: 'h'
              }
            }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-summary]').text()).toBe('undo merge')
    expect(w.find('[data-test=plan-lines]').text()).toContain('restore 5')
    expect(w.text()).toContain('careful')
    expect(w.text()).toContain('op 5 came after')
    const apply = w.find('[data-test=plan-apply]')
    expect(apply.attributes('disabled')).toBeDefined()
    await w.find('#plan-force').setValue(true)
    expect(w.find('[data-test=plan-apply]').attributes('disabled')).toBeUndefined()
    await w.find('[data-test=plan-apply]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(w.find('[data-test=plan-done]').text()).toContain('undone')
    // the plan stays under the result
    expect(w.find('[data-test=plan-lines]').text()).toContain('restore 5')
  })

  it('follows a queued job to its end: working, then its result or its error', async () => {
    for (const [status, step] of [
      ['done', 'done'],
      ['failed', 'error']
    ] as const) {
      const id = status.length
      const job = { id, kind: 'repack', title: 'M: files', status: 'running', origin: '' }
      const p = usePlan()
      await p.open({
        title: 'Files',
        verb: 'Make',
        run: async (apply) =>
          ({
            applied: apply,
            plan: { kind: 'layout', lines: ['x'], hash: 'h' },
            ...(apply && { job, result: { kind: 'layout', summary: 'queued: M' } })
          }) as unknown as ChangeResponse
      })
      await p.apply()
      expect(p.step).toBe('working')
      const data = { ...job, status, message: 'made', error: 'disk full' }
      useJobs().apply({ seq: 1, topic: 'job', kind: 'updated', data } as never)
      await nextTick()
      expect(p.step).toBe(step)
      if (step === 'done') expect(p.result?.result?.summary).toBe('made')
      else expect(p.error).toBe('disk full')
    }
  })

  it('offers undo and the operations as buttons once done, no Close; undo runs the undo', async () => {
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'manage'],
      admin: false,
      hide_unavailable: true
    }
    const calls: string[] = []
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (url) => {
      calls.push(String(url))
      return new Response(
        JSON.stringify({ applied: false, plan: { kind: 'undo', lines: ['restore'], hash: 'u' } }),
        { status: 200, headers: { 'Content-Type': 'application/json' } }
      )
    })
    const p = usePlan()
    await p.open({
      title: 'Use this cover',
      verb: 'Use',
      run: async (apply): Promise<ChangeResponse> =>
        apply
          ? {
              applied: true,
              result: { kind: 'cover', op: 7, summary: 'cover switched' },
              undo: 'mangal library undo 7'
            }
          : { applied: false, plan: { kind: 'cover', lines: ['x'], hash: 'h' } }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    await w.find('[data-test=plan-apply]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(w.find('[data-test=plan-ops]').exists()).toBe(true)
    expect(w.findAll('.modal-footer button').map((b) => b.text())).not.toContain('Close')
    await w.find('[data-test=plan-undo]').trigger('click')
    await vi.waitFor(() => expect(p.step).toBe('review'))
    expect(calls[0]).toContain('/ops/7/undo')
    expect(p.spec?.title).toBe('Undo cover #7')
    fetchMock.mockRestore()
  })

  it('plans again with a field ticked to keep, unticked by default', async () => {
    const p = usePlan()
    const sent: string[][] = []
    const kept: string[] = []
    await p.open({
      title: 'Rewrite',
      verb: 'Rewrite',
      keep: {
        label: 'Keep:',
        options: (plan) => (plan.detail as { Removable: string[] }).Removable,
        kept
      },
      run: async (): Promise<ChangeResponse> => {
        sent.push([...kept])
        const lines = kept.includes('Publisher')
          ? ['kept as the files have them: Publisher']
          : ['Publisher: "Shueisha" removed']
        return {
          applied: false,
          plan: {
            kind: 'rewrite-metadata',
            lines,
            hash: String(kept.length),
            detail: { Removable: ['Publisher', 'Tags'] }
          }
        }
      }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    const boxes = w.findAll('[data-test=plan-keep] input')
    expect(boxes.map((b) => (b.element as HTMLInputElement).checked)).toEqual([false, false])
    await boxes[0]!.setValue(true)
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toEqual([[], ['Publisher']])
    expect(w.find('[data-test=plan-lines]').text()).toContain(
      'kept as the files have them: Publisher'
    )
    expect((w.findAll('[data-test=plan-keep] input')[0]!.element as HTMLInputElement).checked).toBe(
      true
    )
  })

  it('offers the change it may call for once applied, never by itself', async () => {
    const p = usePlan()
    let planned = 0
    const next = {
      title: "Rewrite the files' metadata of Berserk",
      verb: 'Rewrite',
      run: async (): Promise<ChangeResponse> => (
        planned++,
        { applied: false, plan: { kind: 'rewrite-metadata', lines: ['x'], hash: 'n' } }
      )
    }
    await p.open({
      title: 'Make AniList 30 the primary',
      verb: 'Make primary',
      next: { hint: 'The files still say the old one:', spec: next },
      run: async (apply): Promise<ChangeResponse> =>
        apply
          ? { applied: true, result: { kind: 'link', summary: 'linked' } }
          : { applied: false, plan: { kind: 'link', lines: ['al 30'], hash: 'h' } }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-next]').exists()).toBe(false)
    await w.find('[data-test=plan-apply]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(planned).toBe(0)
    expect(w.find('[data-test=plan-next-hint]').text()).toContain(
      'The files still say the old one:'
    )
    await w.find('[data-test=plan-next]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(planned).toBe(1)
    expect(p.spec?.title).toBe(next.title)
  })

  it('is hidden when idle', () => {
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-dialog]').exists()).toBe(false)
  })
})

describe('PlanDialog summary', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('renders the summary and blocked reasons from their codes', async () => {
    await usePlan().open({
      title: 'Forget',
      verb: 'Forget',
      run: async (): Promise<ChangeResponse> => ({
        applied: false,
        plan: {
          kind: 'forget',
          summary: 'x',
          summary_code: 'plan.summary.forget',
          summary_args: { n: '1' },
          lines: [],
          blocked: ['x', 'plain'],
          blocked_codes: [
            { code: 'plan.blocked.no_folder', args: { title: 'Monster' } },
            { code: '' }
          ],
          hash: 'h'
        }
      })
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-summary]').text()).toBe('forget 1 manga')
    expect(w.text()).toContain('Monster has no folder')
    expect(w.text()).toContain('plain')
  })

  it("shows the library mangas a plan's lines, warnings and result lines name as references", async () => {
    const refs = [{ id: 3, slug: 'berserk', title: 'Berserk' }]
    const line = {
      code: 'plan.summary.move',
      args: { manga: '3', title: 'Berserk', provider: 'mangadex', id: 'x' }
    }
    const p = usePlan()
    await p.open({
      title: 'Change provider',
      verb: 'Apply',
      run: async (apply): Promise<ChangeResponse> =>
        apply
          ? {
              applied: true,
              result: { kind: 'move', op: 2, lines: [{ text: 'english', ...line }], refs }
            }
          : {
              applied: false,
              plan: {
                kind: 'move',
                lines: ['english'],
                line_codes: [line],
                warnings: ['w'],
                warning_codes: [line],
                refs,
                hash: 'h'
              }
            }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    const lines = w.find('[data-test=plan-lines]')
    expect(lines.text()).toContain('change the provider of')
    expect(lines.find('[data-test=manga-ref]').text()).toBe('3/berserk')
    expect(w.find('[data-test=plan-warning] [data-test=manga-ref]').text()).toBe('3/berserk')
    await w.find('[data-test=plan-apply]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(w.find('[data-test=plan-done-line] [data-test=manga-ref]').text()).toBe('3/berserk')
  })
})
