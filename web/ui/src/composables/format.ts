// formatting helpers for the views
import { ref } from 'vue'
import { t } from '@/i18n'
import type { LibraryCover } from '@/api/schemas'

// the IANA zone times are shown in (GET /v1/auth/me's timezone), '' for this device's
export const timeZone = ref('')

// a time in timeZone, in the browser's locale (the API's are UTC)
export function localeTime(d: Date, opts: Intl.DateTimeFormatOptions = {}): string {
  return d.toLocaleString(undefined, timeZone.value ? { ...opts, timeZone: timeZone.value } : opts)
}

export function num(n?: number | null): string {
  if (n === undefined || n === null) return ''
  return Number.isInteger(n) ? String(n) : String(Math.round(n * 100) / 100)
}

// size is go-humanize's Bytes (1000-based, kB), what the TUI and CLI show
export function size(bytes?: number): string {
  if (!bytes) return '0 B'
  const units = ['B', 'kB', 'MB', 'GB', 'TB']
  let i = 0
  let n = bytes
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000
    i++
  }
  return `${n < 10 && i > 0 ? n.toFixed(1) : Math.round(n)} ${units[i]}`
}

export function date(s?: string): string {
  if (!s) return ''
  const d = new Date(s)
  if (isNaN(d.getTime()) || d.getFullYear() < 2000) return ''
  return localeTime(d)
}

export function ago(s?: string): string {
  if (!s) return ''
  const at = new Date(s)
  const d = at.getTime()
  // a zero time (year 1) is none, like date's
  if (isNaN(d) || at.getFullYear() < 2000) return ''
  const sec = Math.round((Date.now() - d) / 1000)
  const abs = Math.abs(sec)
  const day = 86400
  const unit =
    abs < 60
      ? [abs, 's']
      : abs < 3600
        ? [Math.round(abs / 60), 'm']
        : abs < day
          ? [Math.round(abs / 3600), 'h']
          : abs < 60 * day
            ? [Math.round(abs / day), 'd']
            : abs < 365 * day
              ? [Math.round(abs / (30 * day)), 'mo']
              : [Math.round(abs / (365 * day)), 'y']
  return t(sec >= 0 ? 'app.format.ago' : 'app.format.in', { n: unit[0]!, unit: unit[1]! })
}

// chaptersLabel is library ranges after their word: "chapter 117" for one chapter,
// "chapters 1-79, 117" for more (library.ChaptersLabel)
export function chaptersLabel(ranges: string): string {
  return t(/^-?\d+(\.\d+)?$/.test(ranges.trim()) ? 'app.format.chapter' : 'app.format.chapters', {
    ranges
  })
}

export function plural(n: number, one: string, many = one + 's'): string {
  return `${n} ${n === 1 ? one : many}`
}

export const sourceNames: Record<string, string> = {
  al: 'AniList',
  mal: 'MyAnimeList',
  kt: 'Kitsu',
  mu: 'MangaUpdates',
  ap: 'Anime-Planet'
}

export function sourceURL(source: string, id: string): string {
  switch (source) {
    case 'al':
      return `https://anilist.co/manga/${id}`
    case 'mal':
      return `https://myanimelist.net/manga/${id}`
    case 'kt':
      return `https://kitsu.app/manga/${id}`
    case 'mu':
      // the api's ids are the pages' in base 36
      return /^\d+$/.test(id)
        ? `https://www.mangaupdates.com/series/${BigInt(id).toString(36)}`
        : ''
    case 'ap':
      return `https://www.anime-planet.com/manga/${encodeURIComponent(id)}`
  }
  return ''
}

// the site's own search for the query, '' when unknown
export function sourceSearchURL(source: string, q: string): string {
  const e = encodeURIComponent(q)
  switch (source) {
    case 'al':
      return `https://anilist.co/search/manga?search=${e}`
    case 'mal':
      return `https://myanimelist.net/manga.php?q=${e}`
    case 'kt':
      return `https://kitsu.app/manga?text=${e}`
    case 'mu':
      return `https://www.mangaupdates.com/series?search=${e}`
  }
  return ''
}

// the publication statuses (the API's PublicationStatus) for people, unknown for none
export const publicationLabels: Record<string, string> = Object.fromEntries(
  ['releasing', 'finished', 'hiatus', 'cancelled', 'not_yet_released', 'unknown'].map((s) => [
    s,
    t(`app.format.status.${s}`)
  ])
)

// covers, the largest first: the most pixels, then the biggest file
export const byQuality = (a: LibraryCover, b: LibraryCover) =>
  (b.width ?? 0) * (b.height ?? 0) - (a.width ?? 0) * (a.height ?? 0) || b.size - a.size

// covers of the same volume: the language first, then the others by name (none last), regular ones
// before special editions, the newest first
export const byEdition = (language?: string) => (a: LibraryCover, b: LibraryCover) => {
  const locale = (c: LibraryCover) => (c.locale === language ? '' : c.locale || '~')
  return (
    locale(a).localeCompare(locale(b)) ||
    (a.kind ?? '').localeCompare(b.kind ?? '') ||
    b.added.localeCompare(a.added)
  )
}

// languageName is a site's language code in words; MangaDex's own codes (es-la, ja-ro) mean
// something else in the standard
const siteLanguages: Record<string, string> = {
  'es-la': 'es-419',
  'ja-ro': 'ja-Latn',
  'ko-ro': 'ko-Latn',
  'zh-ro': 'zh-Latn'
}
export function languageName(code: string): string {
  try {
    return (
      new Intl.DisplayNames(['en'], { type: 'language' }).of(siteLanguages[code] ?? code) ?? code
    )
  } catch {
    return code
  }
}
