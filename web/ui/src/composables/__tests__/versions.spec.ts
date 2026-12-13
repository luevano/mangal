import { describe, expect, it } from 'vitest'
import type { ChapterVersion } from '@/api/schemas'
import { badgeText, baseOf, byDownload, versionDiff } from '../versions'

const v = (o: Partial<ChapterVersion>): ChapterVersion => ({ id: 1, download: '/m/1.cbz', kind: 'original', format: 'CBZ', size: 1000, created: '2026-12-13T00:00:00Z', ...o })

describe('versions', () => {
  it('groups by chapter and compares to the original', () => {
    const orig = v({ id: 1, provider: 'p', pages: 20, active: true })
    const repack = v({ id: 2, kind: 'repack', file: '1-a.cbz', steps: ['split spreads'], pages: 24, size: 800 })
    const other = v({ id: 3, kind: 'provider', provider: 'q', file: '1-b.zip', format: 'ZIP', pages: 20, size: 1500 })
    const map = byDownload([orig, repack, other, v({ id: 4, download: '/m/2.cbz' })])
    expect(map.get('/m/1.cbz')).toHaveLength(3)
    expect(baseOf(map.get('/m/1.cbz')!)?.id).toBe(1)
    expect(versionDiff(repack, orig)).toEqual(['steps: split spreads', 'pages: 20 → 24 (+4)', 'size: 1.0 kB → 800 B (-20%)'])
    expect(versionDiff(other, orig)).toEqual(['format: CBZ → ZIP', '20 pages', 'size: 1.0 kB → 1.5 kB (+50%)', 'from q'])
    expect(badgeText(other, (p) => p.toUpperCase())).toBe('Q')
    expect(badgeText(repack, (p) => p)).toBe('repack')
  })
})
