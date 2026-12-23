import { t } from '@/i18n'

// a trash batch is named by when it was made, and what made it when it's not an operation's
// (2026-12-18 18-26-50 versions)
const stamp = /^(\d{4}-\d\d-\d\d)[ T_](\d\d)-(\d\d)-(\d\d)(?:\D|$)/
export function batchAt(name: string) {
  const m = stamp.exec(name)
  return m ? new Date(`${m[1]}T${m[2]}:${m[3]}:${m[4]}`).toISOString() : undefined
}
export function batchKind(name: string) {
  const kind = stamp.test(name) ? name.slice(19).trim() : ''
  return kind === 'versions' ? t('trash.versions') : kind
}
