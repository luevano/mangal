// what a processing picker (ProcessingPicker) picks: nothing, the manga's, the server's
// default, a profile, or its own steps (custom)
import type {
  ChapterFileInfo,
  Processing,
  ProcessingProfile,
  UpscalerInfo,
  VersionList
} from '@/api/schemas'
import { size } from './format'
import { upscalerNames } from './versions'

export type ProcessingPick = 'none' | 'manga' | 'default' | 'profile' | 'custom'
export interface ProcessingChoice {
  pick: ProcessingPick
  profile?: number
  custom?: Processing
}

// a stored processing as a choice: null the default, {} none, a profile, else its own steps
export function choiceOf(p: Processing | null | undefined): ProcessingChoice {
  if (p == null) return { pick: 'default' }
  if (p.profile) return { pick: 'profile', profile: p.profile }
  return hasSteps(p) ? { pick: 'custom', custom: { ...p } } : { pick: 'none' }
}

// the name of a manga's profile as its versions give it: "no owner" after one whose user
// was removed, "deleted profile" for one that isn't there
export function mangaProfileName(v?: VersionList): string | undefined {
  if (v?.profile_deleted) return 'deleted profile'
  return v?.profile && v.profile_ownerless ? `${v.profile} (no owner)` : v?.profile
}

// a manga's own processing from a choice: null the default, {} none
export function storedOf(c: ProcessingChoice): Processing | null {
  if (c.pick === 'default') return null
  if (c.pick === 'profile') return { profile: c.profile }
  if (c.pick === 'custom') return { ...c.custom }
  return {}
}

export function hasSteps(p?: Processing | null): boolean {
  return (
    !!p &&
    (!!p.split || !!p.webp || !!p.upscale || (!!p.format && p.format.toUpperCase() !== 'CBZ'))
  )
}

// what the choice does, its steps: the manga's and the default's as given (resolved by the
// server), a profile's from the list
export interface Sources {
  manga?: Processing
  default?: Processing
  profiles: ProcessingProfile[]
}
export function resolve(c: ProcessingChoice, s: Sources): Processing {
  switch (c.pick) {
    case 'manga':
      return s.manga ?? {}
    case 'default':
      return s.default ?? {}
    case 'profile':
      return s.profiles.find((p) => p.id === c.profile)?.processing ?? {}
    case 'custom':
      return c.custom ?? {}
  }
  return {}
}

// the steps a one-off action (a repack, a version fetch) sends: a profile by id, the others'
// steps (the manga's profile may be someone else's own); undefined for nothing
export function requestOf(c: ProcessingChoice, s: Sources): Processing | undefined {
  if (c.pick === 'profile') return { profile: c.profile }
  const p = { ...resolve(c, s) }
  delete p.profile
  return hasSteps(p) ? p : undefined
}

// the upscaler the steps need that isn't ready on the server, undefined when none
export function missingUpscaler(
  p: Processing,
  upscalers: UpscalerInfo[] = []
): UpscalerInfo | undefined {
  if (!p.upscale) return undefined
  const u = upscalers.find((x) => x.tool === p.upscale!.tool)
  return u && !u.ready ? u : undefined
}

// a processing's steps, one short badge each: "upscale 2× (waifu2x)", "split", "WebP 90", "ZIP"
export function stepBadges(p?: Processing | null): string[] {
  const out: string[] = []
  if (p?.upscale)
    out.push(
      `upscale ${p.upscale.scale ?? 2}× (${upscalerNames[p.upscale.tool]?.split('-')[0] ?? p.upscale.tool})`
    )
  if (p?.split) out.push(p.split_mode === 'fold' ? 'split at the fold' : 'split')
  if (p?.webp) out.push(`WebP ${p.quality || 90}`)
  if (p?.format && p.format.toUpperCase() !== 'CBZ') out.push(p.format.toUpperCase())
  return out
}

// an upscale holds the chapter's pages in memory, upscaled, until they're written: an
// estimate from its page size × scale² (PNG ≈ 3 bytes a pixel, WebP far less) when its info
// is known, else the warning in general; "" without an upscale
export function memoryNote(p: Processing, info?: ChapterFileInfo): string {
  if (!p.upscale) return ''
  const scale = p.upscale.scale ?? 2
  if (info?.width && info.height && info.pages) {
    const bytes = info.pages * info.width * info.height * scale * scale * (p.webp ? 0.5 : 3)
    return `About ${size(bytes)} in memory for this chapter (an estimate): its pages are held, upscaled, while it's written.`
  }
  return "The whole chapter is held in memory while it's written: a 4× upscale of a long chapter can take several GB."
}
