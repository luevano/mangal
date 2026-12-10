import { describe, expect, it } from 'vitest'
import { renameRows } from '../renames'

describe('renameRows', () => {
  it('splits out the changed part of each folder rename', () => {
    const rows = renameRows([
      'Weeb Central/Berserk -> Weeb Central/Berserk (1989) [alid-30002]',
      'skip Other: no metadata found for AniList 1',
      'remove Old once empty',
      'One Piece (2021) [mpid-1] -> One Piece (2021) [mangaplus-1]'
    ])
    expect(rows.map((r) => r.changed)).toEqual([
      ['Berserk', ' (1989) [alid-30002]', ''],
      ['One Piece (2021) [m', 'angaplus', '-1]']
    ])
  })
})
