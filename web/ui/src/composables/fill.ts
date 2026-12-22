import { t } from '@/i18n'
import client, { ok } from '@/api/client'
import type { ChangeResponse, FillRequest } from '@/api/schemas'
import type { ChapterPick, PlanSpec } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

// the fill of a provider manga's unavailable chapters from another provider, as the plan
// dialog's spec (no hash: the job checks again when it runs): the library manga's
// "From another provider"
export function fillSpec(provider: string, body: () => FillRequest, title: string): PlanSpec {
  const providers = useProviders()
  const pick: ChapterPick = {}
  async function run(apply: boolean, fresh?: string[]): Promise<ChangeResponse> {
    const b = { ...body(), fresh }
    if (apply && pick.numbers) b.chapters = pick.numbers.join(',')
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
        summary: t(
          'plan.fill.summary',
          { from: fromText(providers.name(r.from ?? b.from), r.from_manga_title) },
          r.found.length
        ),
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
    again: (id) => run(false, [id])
  }
}

// fromText is the other provider of a fill or version fetch, with its manga's title
export function fromText(provider: string, title?: string): string {
  return title ? t('plan.fill.from_titled', { provider, title }) : provider
}

// queuedText is a fill's or version fetch's result: its job queued, else nothing to get
export function queuedText(job?: string): string {
  return job ? t('plan.fill.queued', { title: job }) : t('plan.fill.nothing')
}
