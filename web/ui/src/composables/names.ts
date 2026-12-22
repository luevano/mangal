import { computed, ref, type Ref } from 'vue'

// a chapter's names on two sides, compared: only the case, the punctuation or a "Chapter 5:"
// before it differ
export const plainName = (name = '') =>
  name
    .replace(/^(chapter|ch|episode|ep)\.?\s*\d+(\.\d+)?\s*[:.–—-]\s*(?=\S)/i, '')
    .normalize('NFKD')
    .toLowerCase()
    .replace(/&/g, 'and')
    .replace(/[^\p{L}\p{N}]/gu, '')
export const nameMark = (a?: string, b?: string) =>
  !plainName(a) || plainName(a) !== plainName(b) ? '' : a === b ? '=' : '≈'

// the names picked per chapter or a whole side, the plan's at first: can says a chapter has
// two to pick from, planned that the plan takes the other side's, plain that the other's is
// only its number (a whole side leaves those out), gives that the manga's own side takes the
// other's for it
export function useNamePicks<T>(
  chapters: Ref<T[]>,
  o: {
    key: (c: T) => string
    can: (c: T) => boolean
    planned: (c: T) => boolean
    plain: (c: T) => boolean
    gives?: (c: T) => boolean
  }
) {
  const named = ref(new Map<string, boolean>())
  const isTheirs = (c: T) => named.value.get(o.key(c)) ?? o.planned(c)
  const nameable = computed(() => chapters.value.filter(o.can))
  const setName = (c: T, other: boolean) => named.value.set(o.key(c), other)
  const sideHas = (other: boolean, c: T) => (other ? o.planned(c) || !o.plain(c) : !!o.gives?.(c))
  const setSide = (other: boolean) => nameable.value.forEach((c) => setName(c, sideHas(other, c)))
  const isSide = (other: boolean) => nameable.value.every((c) => isTheirs(c) === sideHas(other, c))
  const changed = computed(() => nameable.value.some((c) => isTheirs(c) !== o.planned(c)))
  return { isTheirs, nameable, setName, setSide, isSide, changed }
}
