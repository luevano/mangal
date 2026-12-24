// URLs the browser loads itself (images, files): no bearer header there, the request gets
// the loopback scopes or the page's basic auth.

export function imageURL(url?: string, referer?: string): string {
  if (!url) return ''
  const q = new URLSearchParams({ url })
  if (referer) q.set('referer', referer)
  return `/api/v1/image?${q}`
}

// v: what the cover is (its hash), so a changed cover.jpg isn't the browser's cached one
export function coverURL(manga: number, v?: string): string {
  return `/api/v1/library/mangas/${manga}/cover${v ? `?v=${v}` : ''}`
}

export function coverFileURL(manga: number, cover: number): string {
  // v: browsers still hold images of ids that were given again (before schema 81), for a year
  return `/api/v1/library/mangas/${manga}/covers/${cover}?v=2`
}

// version: one of the chapter's versions instead of the active one; key: the pages list's
// (the file now), so another version at the same path isn't the browser's cached pages
export function libraryPageURL(
  manga: number,
  path: string,
  page: number,
  version?: number,
  key?: string
): string {
  const q = new URLSearchParams({ path })
  if (version !== undefined) q.set('version', String(version))
  if (key) q.set('v', key)
  return `/api/v1/library/mangas/${manga}/pages/${page}?${q}`
}

// a page (from 0) of a repack's preview, held on the server until kept or discarded; its
// id is new for each preview, so it keys the browser's cache as the pages list's key does
export function previewPageURL(preview: string, page: number): string {
  return `/api/v1/library/previews/${encodeURIComponent(preview)}/pages/${page}`
}

export function chapterFileURL(
  manga: number,
  path: string,
  inline = false,
  version?: number
): string {
  const q = new URLSearchParams({ path })
  if (inline) q.set('inline', 'true')
  if (version !== undefined) q.set('version', String(version))
  return `/api/v1/library/mangas/${manga}/file?${q}`
}

export function providerPageURL(
  provider: string,
  mangaID: string,
  chapter: number,
  volume: number | undefined,
  page: number
): string {
  const q = new URLSearchParams({ manga_id: mangaID, chapter: String(chapter) })
  if (volume !== undefined) q.set('volume', String(volume))
  return `/api/v1/providers/${encodeURIComponent(provider)}/pages/${page}?${q}`
}

export function mangaZipURL(manga: number): string {
  return `/api/v1/library/mangas/${manga}/zip`
}

export function providerIconURL(provider: string): string {
  return `/api/v1/providers/${encodeURIComponent(provider)}/icon`
}

export function metadataIconURL(source: string): string {
  return `/api/v1/metadata/${encodeURIComponent(source)}/icon`
}
