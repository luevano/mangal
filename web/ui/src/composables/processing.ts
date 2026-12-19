// what a processing picker (ProcessingPicker) picks: nothing, the manga's, the server's
// default, a profile, or its own steps (custom)
import { computed, type Ref } from 'vue'
import client, { ok } from '@/api/client'
import type { Memory, Processing, ProcessingProfile, UpscalerInfo, VersionList } from '@/api/schemas'
import { useLoad } from './useLoad'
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

// what the server's estimate counts (core.estimateMemory)
const memoryIncludes =
  "It counts the pages held until written, a page being worked on and the upscaler program's own memory (it runs first, so the larger of the two counts), not a GPU's memory."

// the memory note of the picker's InfoTip: the server's estimate for the chapters
// (estimateProcessingMemory) and how the run goes, else, for an upscale, the warning in
// general; "" when there's nothing to say
export function memoryNote(p: Processing, m?: Memory): string {
  if (m?.bytes) {
    const avail = m.available ? `; ${size(m.available)} available now` : ''
    if (m.blocked) return `Can't run: it ${m.blocked}.`
    if (m.stream)
      return `Written page by page, too big to hold in memory: about ${size(m.bytes)} held, ${size(m.streamed)} page by page (an estimate${avail}). No preview then. ${memoryIncludes}`
    return `About ${size(m.bytes)} in memory at most (an estimate${avail}): the pages are held until the chapter is written. ${memoryIncludes}`
  }
  if (!p.upscale) return ''
  return "The whole chapter is held in memory while it's written: a 4× upscale of a long chapter can take several GB. Before, the upscaler program's own memory: from about 400 MB to over 1 GB for big pages at 4×."
}

// how a run goes, for a plan's memory line
export function memoryMode(m: Memory): string {
  if (m.stream) return m.limit === 'always' ? 'streamed page by page' : 'streamed: too big for memory'
  return 'in memory'
}

// the server's memory estimate of the steps for the manga's chapters (every one without),
// again when they change; undefined while closed or with nothing to do
export function useMemoryEstimate(
  manga: () => number | undefined,
  chapters: () => string[],
  steps: () => Processing | undefined
): Ref<Memory | undefined> {
  const load = useLoad(
    () => {
      const id = manga()
      const processing = steps()
      if (!id || !processing) return Promise.resolve(undefined)
      return ok(
        client.POST('/v1/library/mangas/{id}/processing/memory', {
          params: { path: { id } },
          body: { chapters: chapters(), processing }
        })
      )
    },
    [manga, () => chapters().join('\n'), () => JSON.stringify(steps() ?? null)]
  )
  return computed(() => load.data.value)
}
