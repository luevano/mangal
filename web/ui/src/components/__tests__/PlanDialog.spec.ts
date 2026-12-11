import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import PlanDialog from '../PlanDialog.vue'
import { usePlan } from '@/stores/plan'
import type { ChangeResponse } from '@/api/schemas'

const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }, { path: '/ops', name: 'ops', component: { template: '<div/>' } }] })

describe('PlanDialog', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('shows the plan; a blocked one applies only forced', async () => {
    const p = usePlan()
    await p.open({
      title: 'Undo merge #3',
      verb: 'Apply',
      run: async (apply): Promise<ChangeResponse> =>
        apply
          ? { applied: true, result: { kind: 'undo', op: 4, summary: 'undone' }, undo: 'mangal library undo 4' }
          : { applied: false, plan: { kind: 'undo', summary: 'undo merge', lines: ['restore 5'], warnings: ['careful'], blocked: ['op 5 came after'], forceable: true, hash: 'h' } }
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
    expect(w.find('[data-test=plan-undo]').text()).toContain('mangal library undo 4')
  })

  it('plans again with a field ticked to keep, unticked by default', async () => {
    const p = usePlan()
    const sent: string[][] = []
    const kept: string[] = []
    await p.open({
      title: 'Rewrite',
      verb: 'Rewrite',
      keep: { label: 'Keep:', options: (plan) => (plan.detail as { Removable: string[] }).Removable, kept },
      run: async (): Promise<ChangeResponse> => {
        sent.push([...kept])
        const lines = kept.includes('Publisher') ? ['kept as the files have them: Publisher'] : ['Publisher: "Shueisha" removed']
        return { applied: false, plan: { kind: 'rewrite-metadata', lines, hash: String(kept.length), detail: { Removable: ['Publisher', 'Tags'] } } }
      }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    const boxes = w.findAll('[data-test=plan-keep] input')
    expect(boxes.map((b) => (b.element as HTMLInputElement).checked)).toEqual([false, false])
    await boxes[0]!.setValue(true)
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toEqual([[], ['Publisher']])
    expect(w.find('[data-test=plan-lines]').text()).toContain('kept as the files have them: Publisher')
    expect((w.findAll('[data-test=plan-keep] input')[0]!.element as HTMLInputElement).checked).toBe(true)
  })

  it('offers the change it may call for once applied, never by itself', async () => {
    const p = usePlan()
    let planned = 0
    const next = { title: 'Rewrite the files\' metadata of Berserk', verb: 'Rewrite', run: async (): Promise<ChangeResponse> => (planned++, { applied: false, plan: { kind: 'rewrite-metadata', lines: ['x'], hash: 'n' } }) }
    await p.open({
      title: 'Make AniList 30 the primary',
      verb: 'Make primary',
      next: { hint: 'The files still say the old one:', spec: next },
      run: async (apply): Promise<ChangeResponse> =>
        apply ? { applied: true, result: { kind: 'link', summary: 'linked' } } : { applied: false, plan: { kind: 'link', lines: ['al 30'], hash: 'h' } }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-next]').exists()).toBe(false)
    await w.find('[data-test=plan-apply]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(planned).toBe(0)
    const hint = w.find('[data-test=plan-next]')
    expect(hint.text()).toContain('The files still say the old one:')
    await hint.find('a').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    expect(planned).toBe(1)
    expect(p.spec?.title).toBe(next.title)
  })

  it('is hidden when idle', () => {
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-dialog]').exists()).toBe(false)
  })
})
