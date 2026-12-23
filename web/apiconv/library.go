package apiconv

import (
	"cmp"
	"path/filepath"
	"strings"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// LibraryPath is the folder relative to root (the download directory), nil when it's elsewhere.
func LibraryPath(root, folder string) *string {
	if rel, err := filepath.Rel(root, folder); err == nil && rel != "." && filepath.IsLocal(rel) {
		return new(filepath.ToSlash(rel))
	}
	return nil
}

// LibraryManga is the library manga as the API answers it: its folder relative to root
// (the download directory), watched when a watch has it.
func LibraryManga(m storage.Manga, root string, watched bool) apiv1.LibraryManga {
	out := apiv1.LibraryManga{Id: m.ID, Title: m.Title, Slug: m.Slug, Path: m.Path(), Chapters: m.Chapters,
		MetadataIds: []apiv1.MetadataID{}, Sources: []apiv1.LibrarySource{}}
	if m.Dir != "" {
		out.Dir = &m.Dir
	}
	out.LibraryPath = LibraryPath(root, m.Path())
	out.Status = new(apiv1.PublicationStatus(m.Status))
	out.StatusUpdated = optTime(m.StatusUpdated)
	if m.Hold != "" {
		out.Hold = &m.Hold
	}
	if m.NewProvider != "" {
		out.NewProvider = &m.NewProvider
	}
	if m.State != "" {
		out.State = new(apiv1.LibraryMangaState(m.State))
	}
	if m.Size > 0 {
		out.Size = &m.Size
	}
	if m.SizeWithVersions > m.Size {
		out.SizeWithVersions = &m.SizeWithVersions
	}
	if m.Latest > 0 {
		out.Latest = &m.Latest
	}
	out.LastDownload = optTime(m.LastDownload)
	if m.StartDate != "" {
		out.StartDate = &m.StartDate
	}
	if m.EndDate != "" {
		out.EndDate = &m.EndDate
	}
	for _, id := range m.MetadataIDs {
		out.MetadataIds = append(out.MetadataIds, apiv1.MetadataID{Source: string(id.Code), Id: id.Raw})
	}
	for _, s := range m.Sources {
		src := apiv1.LibrarySource{Provider: s.Provider, MangaId: s.MangaID, Title: s.Title,
			Moved: optTime(s.Moved), Current: s.Current, Gone: optTime(s.Gone)}
		if core.WebURL(s.URL) {
			src.Url = &s.URL
		}
		out.Sources = append(out.Sources, src)
	}
	if watched {
		out.Watched = &watched
	}
	return out
}

// LibraryMangaOf is the API's library manga as the library's row.
func LibraryMangaOf(m apiv1.LibraryManga) storage.Manga {
	out := storage.Manga{ID: m.Id, Title: m.Title, Slug: m.Slug, Parent: m.Path, Chapters: m.Chapters, Status: string(deref(m.Status)),
		StatusUpdated: deref(m.StatusUpdated), Hold: deref(m.Hold), NewProvider: deref(m.NewProvider), Size: deref(m.Size),
		SizeWithVersions: cmp.Or(deref(m.SizeWithVersions), deref(m.Size)), Latest: deref(m.Latest), LastDownload: deref(m.LastDownload), StartDate: deref(m.StartDate), EndDate: deref(m.EndDate), State: string(deref(m.State))}
	if dir := deref(m.Dir); dir != "" && strings.HasSuffix(m.Path, dir) {
		out.Parent, out.Dir = strings.TrimRight(strings.TrimSuffix(m.Path, dir), `/\`), dir
	}
	for _, id := range m.MetadataIds {
		out.MetadataIDs = append(out.MetadataIDs, core.MetadataIDOf(id.Source, id.Id))
	}
	for _, s := range m.Sources {
		out.Sources = append(out.Sources, storage.Source{Provider: s.Provider, MangaID: s.MangaId, Title: s.Title,
			URL: deref(s.Url), Gone: deref(s.Gone), Moved: deref(s.Moved), Current: s.Current})
	}
	return out
}

// Download is the download as the API answers it.
func Download(d storage.Download) apiv1.Download {
	out := apiv1.Download{Path: d.Path, Provider: d.Provider, MangaId: d.MangaID, MangaTitle: d.MangaTitle,
		Volume: d.Volume, Chapter: d.Chapter, ChapterTitle: d.ChapterTitle, Format: d.Format, Pages: d.Pages, Downloaded: d.Downloaded}
	if d.ChapterURL != "" {
		out.ChapterUrl = &d.ChapterURL
	}
	if d.LibraryManga != 0 {
		out.LibraryManga = &d.LibraryManga
	}
	if d.TitleProvider != "" {
		out.TitleProvider, out.TitleMangaId = &d.TitleProvider, &d.TitleMangaID
	}
	if !d.TitleChanged.IsZero() {
		out.TitleChanged = &d.TitleChanged
	}
	if d.PageFormat != "" {
		out.PageFormat = &d.PageFormat
	}
	if d.Size > 0 {
		out.Size = &d.Size
	}
	if !d.Gone.IsZero() {
		out.Gone = &d.Gone
	}
	return out
}

// LibraryDownload is a library chapter's download with whether it's linked to its provider
// manga, oldSite the closed site it's from ("" for none): an id of that site isn't one now.
func LibraryDownload(d storage.Download, oldSite string) apiv1.Download {
	out := Download(d)
	if oldSite != "" {
		out.OldSite = &oldSite
	}
	if d.Provider != "" && (d.MangaID == "" || oldSite != "" && d.OriginNote != storage.OriginSet) {
		out.Unlinked = new(true)
	}
	return out
}

// DownloadOf is the API's download as the library's row.
func DownloadOf(d apiv1.Download) storage.Download {
	return storage.Download{Path: d.Path, LibraryManga: deref(d.LibraryManga), Provider: d.Provider, MangaID: d.MangaId, MangaTitle: d.MangaTitle,
		Volume: d.Volume, Chapter: d.Chapter, ChapterTitle: d.ChapterTitle, ChapterURL: deref(d.ChapterUrl),
		Format: d.Format, Pages: d.Pages, Downloaded: d.Downloaded, TitleProvider: deref(d.TitleProvider),
		TitleMangaID: deref(d.TitleMangaId), TitleChanged: deref(d.TitleChanged), PageFormat: deref(d.PageFormat), Size: deref(d.Size), Gone: deref(d.Gone)}
}
