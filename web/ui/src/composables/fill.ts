import { t } from '@/i18n'
import client, { ok } from '@/api/client'
import type { ChangeResponse, FillRequest } from '@/api/schemas'
import type { ChapterPick, PlanSpec } from '@/stores/plan'

// the fill of a provider manga's unavailable chapters from another provider, as the plan
// dialog's spec (no hash: the job checks again when it runs): the library manga's
// "From another provider"
export function fillSpec(provider: string, body: () => FillRequest, title: string): PlanSpec {
  const pick: ChapterPick = {}
  // the plan's switch (FetchPlan): numbers that restart each volume
  const choice = { by_volume: false }
  async function run(apply: boolean, fresh?: string[]): Promise<ChangeResponse> {
    const b = { ...body(), fresh }
    if (choice.by_volume) b.by_volume = true
    const picked = choice.by_volume ? pick.positions : pick.numbers
    if (apply && picked) b.chapters = picked.join(',')
    if (apply && pick.titles) b.from_titles = pick.titles
    const r = await ok(
      client.POST('/v1/providers/{provider}/fill', {
        params: { path: { provider }, query: apply ? { apply: true } : {} },
        body: b
      })
    )
    return {
      applied: apply,
      plan: {
        kind: 'fill',
        hash: '',
        lines: r.lines,
        line_codes: r.line_codes,
        warnings: r.warnings,
        warning_codes: r.warning_codes,
        nothing: !r.found.length,
        detail: r
      },
      result: apply ? { kind: 'fill', summary: queuedText(r.job?.title) } : undefined
    }
  }
  return {
    title: t('plan.fill.title', { title }),
    verb: t('plan.verb.get_them'),
    run: (apply) => run(apply),
    pick,
    choice,
    again: (id) => run(false, [id])
  }
}

// queuedText is a fill's or version fetch's result: its job queued, else nothing to get
export function queuedText(job?: string): string {
  return job ? t('plan.fill.queued', { title: job }) : t('plan.fill.nothing')
}
