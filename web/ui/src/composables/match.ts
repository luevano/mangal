// a metadata search's match score (0 to 1) against the server's cutoff c (metadata.match_score):
// every band comes from c alone, green from halfway between c and 1, yellow from c, orange
// down to 0.15 under c, red below
export type MatchLevel = 'good' | 'fair' | 'low' | 'bad'

export function matchLevel(score: number, cutoff: number): MatchLevel {
  // in whole percents, as shown (and 0.85 - 0.15 isn't 0.7 in floats)
  const s = Math.round(score * 100)
  const c = Math.round(cutoff * 100)
  if (2 * s >= 100 + c) return 'good'
  if (s >= c) return 'fair'
  if (s >= c - 15) return 'low'
  return 'bad'
}

export function percent(score: number): string {
  return `${Math.round(score * 100)}%`
}

// what a score says of its match, the same words wherever one shows: under the cutoff a
// person has to look at it
export function matchWords(score: number, cutoff: number): string {
  return Math.round(score * 100) < Math.round(cutoff * 100) ? 'needs review' : ''
}
