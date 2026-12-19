import { t } from '@/i18n'
import client, { ok } from '@/api/client'
import type { ChangeResponse, FillRequest } from '@/api/schemas'
import type { PlanSpec } from '@/stores/plan'
import { useProviders } from '@/stores/providers'

// the fill of a provider manga's unavailable chapters from another provider, as the plan
// dialog's spec (no hash: the job checks again when it runs); the provider page's Fill and the
// library manga's "From another provider"
export function fillSpec(provider: string, body: () => FillRequest, title: string): PlanSpec {
  const providers = useProviders()
  async function run(apply: boolean): Promise<ChangeResponse> {
    const b = body()
    const r = await ok(client.POST('/v1/providers/{provider}/fill', { params: { path: { provider }, query: apply ? { apply: true } : {} }, body: b }))
    const from = `${providers.name(r.from ?? b.from)}${r.from_manga_title ? ` "${r.from_manga_title}"` : ''}`
    return {
      applied: apply,
      plan: { kind: 'fill', hash: '', summary: `${r.found.length} chapters from ${from}`, lines: r.lines, warnings: r.warnings, nothing: !r.found.length, detail: r },
      result: apply ? { kind: 'fill', summary: r.job ? `Queued: ${r.job.title}` : 'Nothing to get.' } : undefined
    }
  }
  return { title: `Get the unavailable chapters of ${title}`, verb: t('plan.verb.get_them'), run }
}
