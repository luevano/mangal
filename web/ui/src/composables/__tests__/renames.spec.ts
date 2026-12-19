import { describe, expect, it } from 'vitest'
import {
  changed,
  filterFolders,
  folderSummary,
  insertAt,
  problemText,
  splitPath,
  type RenameFolder
} from '../renames'

const folders: RenameFolder[] = [
  {
    from: 'Weeb Central/Berserk',
    to: 'Weeb Central/Berserk (1989) [alid-30002]',
    renamed: true,
    metadata_code: 'al',
    metadata_id: '30002'
  },
  { from: 'mango-mangasee/Kingdom', to: 'mango-weebcentral/Kingdom', moved: true },
  {
    from: 'Other',
    to: 'Other',
    fallback: true,
    gaps: [{ kind: 'no_metadata', message: 'no metadata linked' }]
  },
  { from: 'Taken', to: 'Berserk (1989) [alid-30002]', renamed: true, skip: 'Berserk exists' },
  { from: 'Same', to: 'Same', chapters: [{ from: '1.cbz', to: '[0001] Chapter 1.cbz' }] },
  { from: 'Stays', to: 'Stays' }
]

describe('renames', () => {
  it('splits out the changed part', () => {
    expect(changed('Berserk', 'Berserk (1989) [alid-30002]')).toEqual([
      'Berserk',
      ' (1989) [alid-30002]',
      ''
    ])
    expect(changed('One Piece (2021) [mpid-1]', 'One Piece (2021) [mangaplus-1]')).toEqual([
      'One Piece (2021) [m',
      'angaplus',
      '-1]'
    ])
    expect(splitPath('mango-mangasee/Kingdom')).toEqual(['mango-mangasee', 'Kingdom'])
    expect(splitPath('Kingdom')).toEqual(['', 'Kingdom'])
  })

  it('counts and filters the folders', () => {
    expect(folderSummary(folders)).toEqual({
      renamed: 1,
      moved: 1,
      chapters: 1,
      gaps: 2,
      unchanged: 3
    })
    expect(filterFolders(folders, 'changes').map((f) => f.from)).toEqual([
      'Weeb Central/Berserk',
      'mango-mangasee/Kingdom',
      'Same'
    ])
    expect(filterFolders(folders, 'gaps').map((f) => f.from)).toEqual(['Other', 'Taken'])
    expect(filterFolders(folders, 'all')).toHaveLength(6)
  })

  it('tells where a problem is and inserts at the caret', () => {
    expect(problemText({ message: 'unclosed action', line: 2 })).toBe('line 2: unclosed action')
    expect(problemText({ message: "can't evaluate field Nope", line: 1, col: 12 })).toBe(
      "line 1, col 12: can't evaluate field Nope"
    )
    expect(problemText({ message: 'x' })).toBe('x')
    expect(insertAt('{{ .Name }} x', 12, 13, '{{ .Manga.ID }}')).toEqual([
      '{{ .Name }} {{ .Manga.ID }}',
      27
    ])
  })
})
