import { t } from '@/i18n'
import type { ColumnDef } from './useColumns'

// the chapter tables' columns, one definition for both (the library manga's, a provider
// manga's): # and Title fixed (the versions tree hangs from #, the toggle sits in Title), the
// rest shown from a width up (phones keep #, Title, read), optional ones hidden until shown
const col = (id: string, extra: Partial<ColumnDef> = {}): ColumnDef => ({
  id,
  label: t(`chapters.column.${id}`),
  ...extra
})
const number = col('number', { fixed: true, class: 'col-fit' })
const title = col('title', { fixed: true })
const volume = col('volume', { class: 'd-none d-sm-table-cell col-fit' })
const size = col('size', { class: 'd-none d-md-table-cell col-fit' })
const read = col('read', { icon: 'bi-check2', class: 'col-fit' })

export const libraryChapterColumns = (): ColumnDef[] => [
  number,
  title,
  volume,
  col('provider', { class: 'd-none d-md-table-cell col-fit' }),
  col('format', { class: 'd-none d-lg-table-cell col-fit' }),
  size,
  col('downloaded', { class: 'd-none d-lg-table-cell col-fit' }),
  read,
  col('pages', { class: 'text-end col-fit', optional: true }),
  col('versions', { class: 'text-end col-fit', optional: true }),
  col('last_read', { class: 'col-fit', optional: true }),
  col('file', { class: 'text-break', optional: true })
]

export const providerChapterColumns = (): ColumnDef[] => [
  number,
  title,
  volume,
  col('downloaded', { icon: 'bi-download', class: 'col-fit' }),
  size,
  read
]
