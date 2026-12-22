import { describe, expect, it } from 'vitest'
import type { ChapterVersion } from '@/api/schemas'
import {
  baseOf,
  byDownload,
  comparable,
  originalAgain,
  originOf,
  repackFormatLabel,
  titleRest,
  versionDiff,
  versionLabel
} from '../versions'

const v = (o: Partial<ChapterVersion>): ChapterVersion => ({
  id: 1,
  download: '/m/1.cbz',
  kind: 'original',
  format: 'CBZ',
  size: 1000,
  created: '2026-12-13T00:00:00Z',
  ...o
})

describe('originalAgain', () => {
  const d = { provider: 'p', manga_id: 'm' }
  const v = { download: '/1.cbz', format: 'CBZ', size: 1, created: '' }
  const repack = { ...v, id: 2, kind: 'repack', active: true }
  it('only for a repack in use whose original is not kept', () => {
    expect(originalAgain(d, [repack])).toEqual(d)
    expect(originalAgain(d, [{ ...v, id: 1, kind: 'original', active: true }])).toBeUndefined()
    const original = { ...v, id: 1, kind: 'original', provider: 'p' }
    expect(originalAgain(d, [{ ...repack, source: 1 }, original])).toBeUndefined()
    expect(originalAgain(d, [repack, { ...original, kind: 'provider' }])).toBeUndefined()
    expect(originalAgain(d, [repack, { ...original, provider: 'q' }])).toEqual(d)
  })
})

describe('versions', () => {
  it('groups by chapter and compares to the original', () => {
    const orig = v({ id: 1, provider: 'p', pages: 20, active: true })
    const repack = v({
      id: 2,
      kind: 'repack',
      file: '1-a.cbz',
      steps: ['split spreads'],
      pages: 24,
      size: 800
    })
    const other = v({
      id: 3,
      kind: 'provider',
      provider: 'q',
      file: '1-b.zip',
      format: 'ZIP',
      pages: 20,
      size: 1500
    })
    const map = byDownload([orig, repack, other, v({ id: 4, download: '/m/2.cbz' })])
    expect(map.get('/m/1.cbz')).toHaveLength(3)
    expect(baseOf(map.get('/m/1.cbz')!)?.id).toBe(1)
    expect(versionDiff(repack, orig)).toEqual([
      'steps: split spreads',
      'pages: 20 → 24 (+4)',
      'size: 1.0 kB → 800 B (-20%)'
    ])
    expect(versionDiff(other, orig)).toEqual([
      'format: CBZ → ZIP',
      '20 pages',
      'size: 1.0 kB → 1.5 kB (+50%)'
    ])
  })

  it('finds where a version came from, a repack through its source', () => {
    const other = v({ id: 3, kind: 'provider', provider: 'q', manga_title: 'B (Official Colored)' })
    const repack = v({ id: 4, kind: 'repack', source: 3 })
    const again = v({ id: 5, kind: 'repack', source: 4 })
    const list = [v({ id: 1, provider: 'p', active: true }), other, repack, again]
    expect(originOf(again, list).id).toBe(3)
    expect(originOf(v({ id: 6, kind: 'repack', source: 9 }), list).id).toBe(6)
    expect(versionLabel(other, (p) => p.toUpperCase())).toBe('From Q: B (Official Colored)')
    expect(versionLabel(list[0]!, (p) => p)).toBe('Original from p')
  })

  it('splits a title only where it literally goes past the library title', () => {
    expect(titleRest('Chainsaw Man (Official Colored)', 'Chainsaw Man')).toEqual([
      'Chainsaw Man',
      ' (Official Colored)'
    ])
    expect(titleRest('Chainsaw Man Colored', 'Chainsaw-Man')).toEqual(['Chainsaw Man Colored', ''])
    expect(titleRest('Chainsaw Man', 'Chainsaw Man')).toEqual(['Chainsaw Man', ''])
    expect(titleRest('Chainsaw Man', undefined)).toEqual(['Chainsaw Man', ''])
  })

  it('says when the page size differs', () => {
    const base = {
      id: 1,
      download: 'd',
      kind: 'original',
      format: 'CBZ',
      size: 100,
      created: '',
      active: true,
      info: { size: 100, mtime: 0, pages: 1, read: '', width: 800, height: 1200 }
    }
    const v = {
      ...base,
      id: 2,
      active: false,
      kind: 'provider',
      info: { ...base.info, width: 1600, height: 2400 }
    }
    expect(versionDiff(v, base)).toContain('page size: 800×1200 → 1600×2400')
  })

  it('never compares a PDF', () => {
    const orig = v({ id: 1, active: false })
    expect(comparable(v({ id: 2, kind: 'repack', format: 'EPUB' }), orig)).toBe(true)
    expect(comparable(v({ id: 2, kind: 'repack', format: 'PDF' }), orig)).toBe(false)
    expect(comparable(v({ id: 2, kind: 'repack' }), v({ id: 1, format: 'PDF' }))).toBe(false)
    expect(comparable(orig, orig)).toBe(false)
    expect(comparable(orig, undefined)).toBe(false)
    expect(repackFormatLabel('PDF')).toBe('PDF (read only)')
    expect(repackFormatLabel('TARGZ')).toBe('TARGZ (no metadata)')
  })
})
