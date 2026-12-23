import type { components } from '@/api/mangal'

// the plans' details: Go's JSON of core.detailTypes (field names as Go's, nil slices null);
// the newer ones are in the API spec
type S = components['schemas']
export type CoverDetail = S['CoverDetail']
export type CoverDeleteDetail = S['CoverDeleteDetail']
export type VersionDetail = S['VersionDetail']
export type RepackDetail = S['RepackDetail']
export type LayoutDetail = S['LayoutDetail']
export type BindDetail = S['BindDetail']
export type FillPlan = S['FillPlan']
export type Outcome = S['Outcome']

export interface Manga {
  ID: number
  Title: string
  Slug?: string
  Parent: string
  Dir: string
  Chapters: number
  MetadataIDs?: { raw: string; code: string }[] | null
  Sources: { Provider: string; MangaID: string; Title: string; Current?: boolean }[] | null
}
export interface Download {
  Path: string
  Provider: string
  Chapter: number
  ChapterTitle: string
  Format: string
  // when a scan found its file gone (Go's zero time while it's there)
  Gone?: string
}
export interface Binding {
  provider?: string
  manga_id?: string
  source: string
  id: string
  default?: boolean
  primary?: boolean
  origin?: string
  score?: number
  approved?: boolean
}
export interface MangaInfo {
  title: string
  id: string
}
interface DirInfo {
  provider: string
  manga: MangaInfo
  metadata_ids: { raw: string; code: string }[] | null
}
export interface MovePlan {
  Manga: Manga
  Provider: { id: string }
  To: MangaInfo
  HasSource: boolean
  SourceOnly?: boolean
  Full: boolean
  Title: string
  NameFromMetadata: boolean
  // where the folder lands and why, null without a folder
  Outcome?: Outcome | null
  From: string
  Dir: string
  Root: string
  ProviderDirName: string
  Marker: DirInfo | null
  Old: DirInfo | null
  Watch: { id: number; provider: string; title: string } | null
  Watched: { id: number; provider: string; title: string } | null
  Bindings: Binding[] | null
}
export interface DeletePlan {
  Manga: Manga
  Download: Download | null
  Missing: boolean
  Chapters: number
  // the chapter's other versions (a whole manga's: all, deleted with it), the one that
  // takes the chapter's place (null: none, or all_versions), picked by the request
  Versions?: S['ChapterVersion'][] | null
  TakesOver?: S['ChapterVersion'] | null
  Picked?: boolean
  AllVersions?: boolean
}
export interface MergePlan {
  Keep: Manga
  Other: Manga
  Moves: { From: string; To: string }[] | null
  Trashed: string[] | null
  // the ones merged after Other, in the same operation
  More?: MergePlan[]
}
export interface Rename {
  From: string
  To: string
  Skip: string
}
export interface LinkDetail {
  Checked: { Code: string; ID: string; Found: string }[] | null
  Plan: {
    Info: { Manga: Manga }
    Changes: { Code: string; Old: string[] | null; New: string }[] | null
    Marker: DirInfo | null
    Bindings: [string, string][] | null
    Root: string
    Primary: string
    WasPrimary: string
    Rename: Rename | null
    RenameNote: string
    Watches:
      | {
          Watch: { id: number; provider: string; title: string }
          Code: string
          Has: string
          Want: string
        }[]
      | null
    Others: { Manga: Manga; Code: string; ID: string }[] | null
  }
  Renames: boolean
  BindsWatches: boolean
}
export interface AddOther {
  ID: number
  Title: string
  Provider: string
  Folder: string
}
export interface AddDetail {
  Title: string
  Path: string
  Folder: string
  Bindings: Binding[] | null
  Watched?: boolean
  Exists?: boolean
  Other?: AddOther | null
  Provider: string
  MangaID: string
  SourceOf: AddOther | null
  Watch: string
  WatchID: number
  Processing: S['Processing'] | null
  Download: string
  Outcome?: Outcome
}
export interface TrashBatch {
  Name: string
  Path: string
  Files: number
  Size: number
  Folders: { Path: string; Chapters: number; Files: number; Size: number }[] | null
  Op?: Op
}
export interface Op {
  ID: number
  Kind: string
  Summary: string
  SummaryCode: string
  SummaryArgs: Record<string, string> | null
  Started: string
  Finished: string
  Error: string
  Undone: string
  Steps: number
  Origin: string
}
export interface EmptyTrashPlan {
  Batches: TrashBatch[] | null
  Files: number
  Size: number
  Blocked: Op[] | null
}
export interface Read {
  Provider: string
  MangaID: string
  MangaTitle: string
  Chapter: number
  ChapterTitle: string
  LibraryManga: number
  Count: number
  Last: string
}
export interface UndoPlan {
  Op: Op
  Steps:
    { Step: { Kind: string; Path: string; Dest: string }; Action: string; Reason: string }[] | null
  Newer: Op[] | null
  Changed: string[] | null
  ChangedErr: string | null
  SnapshotErr: string | null
}
export interface MarkDetail {
  Marked: { Manga: Manga; Info: DirInfo; Evidence: string }[] | null
  Unchanged: Manga[] | null
}

// the path relative to root (the download directory), the path itself outside it
export function rel(path: string, root?: string): string {
  if (root && path.startsWith(root)) return path.slice(root.length).replace(/^[/\\]/, '') || '.'
  return path
}
export const base = (path: string) => path.split(/[/\\]/).pop() ?? path
// a manga's folder relative to the download directory: its provider folder and name
export const folderOf = (m: Manga) => (m.Dir ? `${base(m.Parent)}/${m.Dir}` : '')
export const chapterNumber = (n: number) => String(Math.round(n * 10) / 10)
export type RenamePlan = S['RenamePlan']
export type RetitleDetail = S['RetitleDetail']
export type OriginDetail = S['OriginDetail']
export type IDLookupPlan = S['IDLookupPlan']
export type UpgradePlan = S['UpgradePlan']
export type BackupsDetail = S['BackupsDetail']
export type MigrateDetail = S['MigrateDetail']
export type SourcesDetail = S['SourcesDetail']
export type DismissPickDetail = S['DismissPickDetail']
export type HealthFixResult = S['HealthFixResult']
