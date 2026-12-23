// chapter versions (MANGA-102): the active one is the chapter, the others are kept in the
// manga folder's .versions/, a row each under the chapter's
import type { ChapterVersion, ChapterFileInfo, ConfigEntry, Processing } from '@/api/schemas'
import { num, size } from './format'
import { t } from '@/i18n'

// the versions of each chapter (by its download's path), the active one first
export function byDownload(list: ChapterVersion[] = []): Map<string, ChapterVersion[]> {
  const out = new Map<string, ChapterVersion[]>()
  for (const v of list) out.set(v.download, [...(out.get(v.download) ?? []), v])
  return out
}

// a version's kind in one word, the same on every badge
export const kindWords: Record<string, string> = {
  get original() {
    return t('library.versions.kind.original')
  },
  get provider() {
    return t('library.versions.kind.provider')
  },
  get repack() {
    return t('library.versions.kind.repack')
  }
}

// the version a repack was made from, when it's still there
export function sourceOf(v: ChapterVersion, list: ChapterVersion[]): ChapterVersion | undefined {
  return v.source ? list.find((x) => x.id === v.source) : undefined
}

// where a processed chapter's original can be got again (its download's provider and manga):
// the repack in use has no source kept, nor is another version from there
export function originalAgain(
  d: { provider: string; manga_id: string } | undefined,
  list: ChapterVersion[]
): { provider: string; manga_id: string } | undefined {
  const v = list.find((x) => x.active)
  if (!d?.provider || !d.manga_id || v?.kind !== 'repack' || sourceOf(v, list)) return
  if (list.some((o) => o.kind !== 'repack' && o.provider === d.provider)) return
  return { provider: d.provider, manga_id: d.manga_id }
}

// where the version came from: its provider, a repack's source's (up the chain)
export function originOf(v: ChapterVersion, list: ChapterVersion[]): ChapterVersion {
  let o = v
  for (let i = 0; o.kind === 'repack' && i < list.length; i++) {
    const src = sourceOf(o, list)
    if (!src) break
    o = src
  }
  return o
}

// what a version is, in a few words
export function versionLabel(v: ChapterVersion, providerName: (id: string) => string): string {
  if (v.kind === 'repack')
    return v.steps?.length
      ? t('library.versions.label.repack_steps', { steps: v.steps.join(', ') })
      : t('library.versions.label.repack')
  const title = v.manga_title ? t('library.versions.label.title', { title: v.manga_title }) : ''
  if (v.kind === 'provider')
    return t('library.versions.label.from', {
      provider: v.provider
        ? providerName(v.provider)
        : t('library.versions.label.another_provider'),
      title
    })
  return v.provider
    ? t('library.versions.label.original_from', { provider: providerName(v.provider), title })
    : t('library.versions.label.original', { title })
}

// a title split where it goes past base, only when it literally starts with it: the full
// title is always shown, the rest (" (Official Colored)") only stands out
export function titleRest(title: string, base?: string): [string, string] {
  return base && title.length > base.length && title.startsWith(base)
    ? [base, title.slice(base.length)]
    : [title, '']
}

// the one the others are compared to: the original (from the provider), else the active one
export function baseOf(versions: ChapterVersion[]): ChapterVersion | undefined {
  return versions.find((v) => v.kind === 'original') ?? versions.find((v) => v.active)
}

// how v differs from base: pages, size, format, steps; one line each
export function versionDiff(v: ChapterVersion, base?: ChapterVersion): string[] {
  const out: string[] = []
  if (v.steps?.length) out.push(t('library.versions.diff.steps', { steps: v.steps.join(', ') }))
  if (!base || base.id === v.id) {
    out.push(
      v.pages
        ? t('library.versions.diff.file_pages', {
            format: v.format,
            size: size(v.size),
            pages: v.pages
          })
        : t('library.versions.diff.file', { format: v.format, size: size(v.size) })
    )
    return out
  }
  if (v.format !== base.format)
    out.push(t('library.versions.diff.format', { from: base.format, to: v.format }))
  if (v.pages && base.pages && v.pages !== base.pages)
    out.push(
      t('library.versions.diff.pages', {
        from: base.pages,
        to: v.pages,
        diff: `${v.pages > base.pages ? '+' : ''}${v.pages - base.pages}`
      })
    )
  else if (v.pages) out.push(t('library.versions.diff.pages_n', { n: v.pages }, v.pages))
  if (v.size && base.size) {
    const pct = Math.round(((v.size - base.size) / base.size) * 100)
    out.push(
      t('library.versions.diff.size', {
        from: size(base.size),
        to: size(v.size),
        pct: `${pct > 0 ? '+' : ''}${num(pct)}`
      })
    )
  }
  const res = (i?: ChapterFileInfo) => (i?.width ? `${i.width}×${i.height}` : '')
  if (res(v.info) && res(base.info) && res(v.info) !== res(base.info))
    out.push(t('library.versions.diff.page_size', { from: res(base.info), to: res(v.info) }))
  return out
}

// a chapter's pages by image format, most first: "jpeg 20, png 2"
export function formats(i?: ChapterFileInfo): string {
  return Object.entries(i?.image_formats ?? {})
    .sort((a, b) => b[1] - a[1])
    .map(([f, n]) => `${f} ${n}`)
    .join(', ')
}

// a chapter's page sizes: the most common, and the range when they differ
export function pageSizes(i?: ChapterFileInfo): string {
  if (!i?.width) return ''
  const range = (lo?: number, hi?: number) => (lo === hi ? `${lo}` : `${lo}–${hi}`)
  return t('library.versions.page_sizes', {
    size: `${i.width}×${i.height}`,
    width: range(i.min_width, i.max_width),
    height: range(i.min_height, i.max_height)
  })
}

// the upscalers (tools.* on the server): their programs' names, realesrgan's models (its
// default first) and the scales each takes
export const upscalerNames: Record<string, string> = {
  waifu2x: 'waifu2x-ncnn-vulkan',
  realesrgan: 'realesrgan-ncnn-vulkan'
}
export const realesrganModels = [
  'realesr-animevideov3',
  'realesrgan-x4plus-anime',
  'realesrgan-x4plus'
]
export function upscalerScales(tool: string, model: string): number[] {
  if (tool === 'waifu2x') return [1, 2, 4, 8, 16, 32]
  if (tool === 'realesrgan') return model === realesrganModels[0] ? [2, 3, 4] : [4]
  return []
}

// a processing's steps in a few words: "upscale 2× (waifu2x), split, WebP 90", "nothing"
// the formats a repack writes (library.RepackFormats); only CBZ and ZIP keep the ComicInfo.xml
// (an EPUB has the metadata in its own), a PDF's pages can't be read back
export const repackFormats = ['CBZ', 'ZIP', 'TAR', 'TARGZ', 'EPUB', 'PDF']
export function repackFormatLabel(f: string): string {
  if (f === 'PDF') return t('processing.format.pdf')
  return f === 'TAR' || f === 'TARGZ' ? t('processing.format.no_metadata', { format: f }) : f
}
export const pdfHelp = t('processing.format.pdf_help')

// a PDF has no pages to compare: false when either version is one
export function comparable(v: ChapterVersion, base?: ChapterVersion): boolean {
  return (
    !!base &&
    base.id !== v.id &&
    v.format.toUpperCase() !== 'PDF' &&
    base.format.toUpperCase() !== 'PDF'
  )
}

export function processingSteps(p?: Processing | null): string {
  const out: string[] = []
  const u = p?.upscale
  if (u)
    out.push(
      u.tool === 'realesrgan'
        ? t('processing.steps.upscale_model', {
            scale: u.scale ?? 2,
            tool: u.tool,
            model: u.model ?? realesrganModels[0]!
          })
        : t('processing.steps.upscale_waifu2x', {
            scale: u.scale ?? 2,
            tool: u.tool,
            noise: u.noise ?? 0
          })
    )
  if (p?.split)
    out.push(t(p.split_mode === 'fold' ? 'processing.steps.split_fold' : 'processing.steps.split'))
  if (p?.webp) out.push(t('processing.steps.webp', { quality: p.quality || 90 }))
  if (p?.format && p.format.toUpperCase() !== 'CBZ')
    out.push(t('processing.steps.as', { format: p.format.toUpperCase() }))
  return out.join(', ') || t('processing.steps.nothing')
}

// what downloads are written as: the server's download.format (its config, CBZ unknown)
export const defaultFormat = (config?: ConfigEntry[]) =>
  String(config?.find((e) => e.key === 'download.format')?.value ?? 'CBZ').toUpperCase()
