import { i18n, t } from '@/i18n'

// runKind is a check run's kind (scheduled, manual, gaps, import) in words, the kind
// itself when the dictionary has none
export const runKind = (kind: string) => (i18n.global.te(`jobs.run_kind.${kind}`) ? t(`jobs.run_kind.${kind}`) : kind)
