import { t } from '@/i18n'
import type { ColumnDef } from './useColumns'

// the chapter tables' columns, one definition for both (the library manga's, a provider
// manga's): # and Title fixed (the versions tree hangs from #, the toggle sits in Title), the
// rest shown from a width up (phones keep #, Title, read), optional ones hidden until shown.
// Narrowing, the table never outgrows the page: the optional ones go first (under 1400px),
// then format and downloaded (1200px), the provider and the size (992px)
const col = (id: string, extra: Partial<ColumnDef> = {}): ColumnDef => ({
  id,
  label: t(`chapters.column.${id}`),
  ...extra
})
const number = col('number', { fixed: true, class: 'col-fit' })
const title = col('title', { fixed: true })
// first, as the order goes by it (on phones the # cell says it, ChapterNumber); shown by itself only when it says something (volumes: the
// list has others than the first)
const volume = (volumes: () => boolean) =>
  col('volume', { class: 'd-none d-sm-table-cell col-fit', optional: () => !volumes() })
const size = col('size', { class: 'd-none d-lg-table-cell col-fit' })
const read = col('read', { icon: 'bi-check2', class: 'col-fit' })

export const libraryChapterColumns = (volumes: () => boolean): ColumnDef[] => [
  volume(volumes),
  number,
  title,
  col('provider', { class: 'd-none d-md-table-cell col-fit' }),
  col('format', { class: 'd-none d-xl-table-cell col-fit' }),
  size,
  col('downloaded', { class: 'd-none d-xl-table-cell col-fit' }),
  read,
  col('pages', { class: 'd-none d-xxl-table-cell text-end col-fit', optional: true }),
  col('versions', { class: 'd-none d-xxl-table-cell text-end col-fit', optional: true }),
  col('last_read', { class: 'd-none d-xxl-table-cell col-fit', optional: true }),
  col('file', { class: 'd-none d-xxl-table-cell text-break', optional: true })
]

export const providerChapterColumns = (volumes: () => boolean): ColumnDef[] => [
  volume(volumes),
  number,
  title,
  col('downloaded', { icon: 'bi-download', class: 'col-fit' }),
  size,
  read
]

interface Position {
  volume: number
  number: number
}
export const hasVolumes = (list: Position[]) => list.some((c) => c.volume && c.volume !== 1)
// volumeOrder sorts chapters by volume, then number. One without a volume (the newest often are,
// or another group's) goes where its number does: the volume of the chapter before it
export function volumeOrder(list: Position[]): (c: Position) => number {
  const known = list
    .filter((c) => c.volume)
    .sort((a, b) => b.number - a.number || b.volume - a.volume)
  const volumeOf = (c: Position) =>
    c.volume || (known.find((k) => k.number <= c.number) ?? known[known.length - 1])?.volume || 0
  // volumes are small
  return (c) => volumeOf(c) * 1e6 + c.number
}

// a chapter row's cells beyond the column's own class
export const chapterCells = {
  volume: 'small',
  provider: 'small',
  format: 'small',
  size: 'small text-nowrap',
  downloaded: 'small',
  pages: 'small',
  versions: 'small',
  last_read: 'small'
}
