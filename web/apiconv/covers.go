package apiconv

import (
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Cover is a library manga's cover as the API answers it.
func Cover(c storage.Cover) apiv1.LibraryCover {
	out := apiv1.LibraryCover{Id: c.ID, Source: c.Source, File: c.File, Hash: c.Hash, Size: c.Size, Added: c.Added}
	if c.PHash != "" {
		out.Phash = &c.PHash
	}
	if c.Width > 0 {
		out.Width, out.Height = &c.Width, &c.Height
	}
	if c.Active {
		out.Active = &c.Active
	}
	if c.Volume != 0 {
		out.Volume = &c.Volume
	}
	if c.VolumeManual {
		out.VolumeManual = &c.VolumeManual
	}
	if c.Locale != "" {
		out.Locale = &c.Locale
	}
	if c.Kind != "" {
		out.Kind = &c.Kind
	}
	return out
}

// CoverOf is the API's cover of the library manga.
func CoverOf(manga int64, c apiv1.LibraryCover) storage.Cover {
	return storage.Cover{ID: c.Id, Manga: manga, Source: c.Source, File: c.File, Hash: c.Hash, PHash: deref(c.Phash), Size: c.Size,
		Width: deref(c.Width), Height: deref(c.Height), Added: c.Added, Active: deref(c.Active),
		Volume: deref(c.Volume), VolumeManual: deref(c.VolumeManual), Locale: deref(c.Locale), Kind: deref(c.Kind)}
}

// CoverList is a library manga's covers as the API answers them.
func CoverList(l core.CoverList) apiv1.CoverList {
	out := apiv1.CoverList{Manga: l.Manga, Covers: make([]apiv1.LibraryCover, len(l.Covers)), Default: l.Default}
	for i, c := range l.Covers {
		out.Covers[i] = Cover(c)
	}
	if l.Precedence != "" {
		out.Precedence = &l.Precedence
	}
	if len(l.Locales) != 0 {
		out.Locales = &l.Locales
	}
	if len(l.Kinds) != 0 {
		out.Kinds = &l.Kinds
	}
	return out
}

// CoverListOf is the API's covers of a library manga.
func CoverListOf(l apiv1.CoverList) core.CoverList {
	out := core.CoverList{Manga: l.Manga, Covers: make([]storage.Cover, len(l.Covers)), Precedence: deref(l.Precedence), Default: l.Default, Locales: deref(l.Locales), Kinds: deref(l.Kinds)}
	for i, c := range l.Covers {
		out.Covers[i] = CoverOf(l.Manga, c)
	}
	return out
}

// CoverFetch is what a cover fetch did, as the API answers it.
func CoverFetch(f core.CoverFetch) apiv1.CoverFetch {
	var out apiv1.CoverFetch
	if len(f.Added) != 0 {
		added := make([]apiv1.LibraryCover, len(f.Added))
		for i, c := range f.Added {
			added[i] = Cover(c)
		}
		out.Added = &added
	}
	if f.Active != 0 {
		out.Active = &f.Active
	}
	if len(f.Warnings) != 0 {
		out.Warnings = &f.Warnings
	}
	if len(f.Failed) != 0 {
		out.Failed = &f.Failed
	}
	if f.Other != 0 {
		out.Other = &f.Other
	}
	return out
}

// CoverFetchOf is the API's cover fetch of the library manga.
func CoverFetchOf(manga int64, f apiv1.CoverFetch) core.CoverFetch {
	out := core.CoverFetch{Active: deref(f.Active), Warnings: deref(f.Warnings), Failed: deref(f.Failed), Other: deref(f.Other)}
	for _, c := range deref(f.Added) {
		out.Added = append(out.Added, CoverOf(manga, c))
	}
	return out
}
