import { t } from '@/i18n'

// a stacked bar's pieces (StackedBar) and how they're grouped: shared with the page that
// lists them, so its rows follow the bar
export interface Piece {
  key: string
  label: string
  value: number
}

export interface Part {
  key: string
  label: string
  value: number
  // the categorical colour, 1-8 by the piece's place in the list (0: Other)
  slot: number
  members: Piece[]
}

export const OTHER = 'other'

// parts are the pieces to draw: zero ones dropped, those under other (two at least)
// grouped into one Other, last
export function groupPieces(pieces: Piece[], other = 0): Part[] {
  const shown = pieces.map((p, i) => ({ p, slot: (i % 8) + 1 })).filter(({ p }) => p.value > 0)
  const small = shown.filter(({ p }) => p.value < other)
  const grouped = small.length >= 2
  const out: Part[] = shown
    .filter((s) => !grouped || !small.includes(s))
    .map(({ p, slot }) => ({ key: p.key, label: p.label, value: p.value, slot, members: [p] }))
  if (grouped)
    out.push({
      key: OTHER,
      label: t('common.stacked.other_name'),
      value: small.reduce((n, { p }) => n + p.value, 0),
      slot: 0,
      members: small.map(({ p }) => p)
    })
  return out
}
