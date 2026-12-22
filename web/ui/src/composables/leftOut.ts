import { t } from '@/i18n'
import { num } from './format'

// chapter numbers as people say them: "1-3, 5, 7.5"
export function numberRanges(numbers: number[]): string {
  const list = [...new Set(numbers)].sort((a, b) => a - b)
  const out: string[] = []
  for (let i = 0; i < list.length; i++) {
    const from = list[i]!
    while (list[i + 1] === list[i]! + 1) i++
    out.push(from === list[i] ? num(from) : `${num(from)}-${num(list[i]!)}`)
  }
  return out.join(', ')
}

// the ticked chapters an action leaves out and why, each reason a sentence ('' for none)
export type LeftOutWhy = 'missing' | 'gone' | 'downloaded' | 'unavailable'
export function leftOut(groups: Partial<Record<LeftOutWhy, number[]>>): string {
  return (Object.entries(groups) as [LeftOutWhy, number[]][])
    .filter(([, list]) => list.length)
    .map(([why, list]) =>
      t(`library.left_out.${why}`, { chapters: numberRanges(list) }, new Set(list).size)
    )
    .join(' ')
}
