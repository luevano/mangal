package core

import (
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// The API's library plans and link info (MANGA-122 F9): core owns their JSON.

// IDLookupPlan is the chapters whose ids a lookup would fill (library.IDLookupPlan).
type IDLookupPlan struct {
	Chapters  int           `json:"chapters"`
	Providers []ProviderIDs `json:"providers"`
}

// ProviderIDs are a provider's chapters of an IDLookupPlan.
type ProviderIDs struct {
	Provider string            `json:"provider"`
	Chapters int               `json:"chapters"`
	Mangas   int               `json:"mangas"`
	Items    []IDLookupChapter `json:"items,omitempty"`
	// CantLookUp is why its site can't be asked (library.Cant*), "" when it can.
	CantLookUp string `json:"cant_look_up,omitempty"`
}

// IDLookupChapter is a chapter of a ProviderIDs.
type IDLookupChapter struct {
	Path       string  `json:"path"`
	ChapterURL string  `json:"chapter_url"`
	Manga      int64   `json:"manga"`
	Title      string  `json:"title"`
	Chapter    float32 `json:"chapter"`
}

// IDLookupPlanOf is the plan on the API.
func IDLookupPlanOf(p library.IDLookupPlan) IDLookupPlan {
	return IDLookupPlan{Chapters: p.Chapters, Providers: convertSlice(p.Providers, func(p library.ProviderIDs) ProviderIDs {
		return ProviderIDs{Provider: p.Provider, Chapters: p.Chapters, Mangas: p.Mangas, CantLookUp: p.CantLookUp,
			Items: convertSlice(p.Items, func(c library.IDLookupChapter) IDLookupChapter { return IDLookupChapter(c) })}
	})}
}

// Library is the plan as the library has it.
func (p IDLookupPlan) Library() library.IDLookupPlan {
	return library.IDLookupPlan{Chapters: p.Chapters, Providers: convertSlice(p.Providers, func(p ProviderIDs) library.ProviderIDs {
		return library.ProviderIDs{Provider: p.Provider, Chapters: p.Chapters, Mangas: p.Mangas, CantLookUp: p.CantLookUp,
			Items: convertSlice(p.Items, func(c IDLookupChapter) library.IDLookupChapter { return library.IDLookupChapter(c) })}
	})}
}

// UpgradePlan is what an upgrade of the library's files would change (library.UpgradePlan).
type UpgradePlan struct {
	Schema     int            `json:"schema"`
	Kinds      []KindCount    `json:"kinds"`
	Mangas     []MangaUpgrade `json:"mangas"`
	UpToDate   int            `json:"up_to_date"`
	Unfillable int            `json:"unfillable,omitempty"`
}

// KindCount is a kind of change of an UpgradePlan and how much it touches.
type KindCount struct {
	Kind     string `json:"kind"`
	What     string `json:"what"`
	File     bool   `json:"file,omitempty"`
	Chapters int    `json:"chapters"`
	Mangas   int    `json:"mangas"`
}

// MangaUpgrade is a manga's part of an UpgradePlan.
type MangaUpgrade struct {
	ID               int64            `json:"id"`
	Title            string           `json:"title"`
	Kinds            []KindRange      `json:"kinds"`
	Chapters         []ChapterUpgrade `json:"chapters,omitempty"`
	Unfillable       []float32        `json:"unfillable,omitempty"`
	UnfillableRanges string           `json:"unfillable_ranges,omitempty"`
	NoSourceID       []ProviderRange  `json:"no_source_id,omitempty"`
}

// KindRange is a kind of change of a manga and its chapters.
type KindRange struct {
	Kind     string `json:"kind"`
	What     string `json:"what"`
	Chapters int    `json:"chapters"`
	Ranges   string `json:"ranges"`
}

// ChapterUpgrade is a chapter's changes.
type ChapterUpgrade struct {
	Path    string        `json:"path"`
	Chapter float32       `json:"chapter"`
	Writer  string        `json:"writer,omitempty"`
	Changes []FieldChange `json:"changes"`
}

// FieldChange is a change of a chapter's field.
type FieldChange struct {
	Kind   string `json:"kind"`
	Field  string `json:"field"`
	File   bool   `json:"file,omitempty"`
	Before string `json:"before"`
	After  string `json:"after,omitempty"`
}

// ProviderRange are a provider's chapters without a source id.
type ProviderRange struct {
	Provider     string `json:"provider"`
	Chapters     int    `json:"chapters"`
	Ranges       string `json:"ranges"`
	NotInstalled bool   `json:"not_installed,omitempty"`
	Gone         bool   `json:"gone,omitempty"`
}

// UpgradePlanOf is the plan on the API.
func UpgradePlanOf(p library.UpgradePlan) UpgradePlan {
	return UpgradePlan{Schema: p.Schema, UpToDate: p.UpToDate, Unfillable: p.Unfillable,
		Kinds: convertSlice(p.Kinds, func(k library.KindCount) KindCount { return KindCount(k) }),
		Mangas: convertSlice(p.Mangas, func(m library.MangaUpgrade) MangaUpgrade {
			return MangaUpgrade{ID: m.ID, Title: m.Title, Unfillable: m.Unfillable, UnfillableRanges: m.UnfillableRanges,
				Kinds: convertSlice(m.Kinds, func(k library.KindRange) KindRange { return KindRange(k) }),
				Chapters: convertSlice(m.Chapters, func(c library.ChapterUpgrade) ChapterUpgrade {
					return ChapterUpgrade{Path: c.Path, Chapter: c.Chapter, Writer: c.Writer,
						Changes: convertSlice(c.Changes, func(f library.FieldChange) FieldChange { return FieldChange(f) })}
				}),
				NoSourceID: convertSlice(m.NoSourceID, func(r library.ProviderRange) ProviderRange { return ProviderRange(r) }),
			}
		}),
	}
}

// Library is the plan as the library has it.
func (p UpgradePlan) Library() library.UpgradePlan {
	return library.UpgradePlan{Schema: p.Schema, UpToDate: p.UpToDate, Unfillable: p.Unfillable,
		Kinds: convertSlice(p.Kinds, func(k KindCount) library.KindCount { return library.KindCount(k) }),
		Mangas: convertSlice(p.Mangas, func(m MangaUpgrade) library.MangaUpgrade {
			return library.MangaUpgrade{ID: m.ID, Title: m.Title, Unfillable: m.Unfillable, UnfillableRanges: m.UnfillableRanges,
				Kinds: convertSlice(m.Kinds, func(k KindRange) library.KindRange { return library.KindRange(k) }),
				Chapters: convertSlice(m.Chapters, func(c ChapterUpgrade) library.ChapterUpgrade {
					return library.ChapterUpgrade{Path: c.Path, Chapter: c.Chapter, Writer: c.Writer,
						Changes: convertSlice(c.Changes, func(f FieldChange) library.FieldChange { return library.FieldChange(f) })}
				}),
				NoSourceID: convertSlice(m.NoSourceID, func(r ProviderRange) library.ProviderRange { return library.ProviderRange(r) }),
			}
		}),
	}
}

// LinkInfo is what tells a library manga's metadata ids (library.LinkInfo). Its JSON keeps
// the Go field names: mangal's own, not a stable API.
type LinkInfo struct {
	Manga   LibraryMangaRecord
	Sources []LinkSource
	Marker  *libmangal.MangaDirInfo
}

// LibraryMangaRecord is a library manga as the database has it (storage.Manga).
type LibraryMangaRecord struct {
	ID            int64
	Title         string
	Parent, Dir   string
	MetadataIDs   []metadata.ID
	Sources       []MangaSource
	Chapters      int
	Size          int64
	Latest        float32
	LastDownload  time.Time
	StartDate     string
	EndDate       string
	Status        string
	StatusUpdated time.Time
	Hold          string
	NewProvider   string
}

// MangaSource is a provider manga of a library manga (storage.Source).
type MangaSource struct {
	Provider, MangaID, Title string
	URL                      string
	Gone                     time.Time
	Moved                    time.Time
	Current                  bool
}

// LinkSource is what tells a library manga's id of a metadata source (library.LinkSource).
type LinkSource struct {
	Code        metadata.IDCode
	Library     []string
	Bindings    []Binding
	Marker, Tag string
}

// LinkInfoOf is the info on the API.
func LinkInfoOf(i library.LinkInfo) LinkInfo {
	m := i.Manga
	return LinkInfo{
		Manga: LibraryMangaRecord{ID: m.ID, Title: m.Title, Parent: m.Parent, Dir: m.Dir, MetadataIDs: m.MetadataIDs,
			Sources:  convertSlice(m.Sources, func(s storage.Source) MangaSource { return MangaSource(s) }),
			Chapters: m.Chapters, Size: m.Size, Latest: m.Latest, LastDownload: m.LastDownload, StartDate: m.StartDate, EndDate: m.EndDate,
			Status: m.Status, StatusUpdated: m.StatusUpdated, Hold: m.Hold, NewProvider: m.NewProvider},
		Sources: convertSlice(i.Sources, func(s library.LinkSource) LinkSource {
			return LinkSource{Code: s.Code, Library: s.Library, Marker: s.Marker, Tag: s.Tag,
				Bindings: convertSlice(s.Bindings, bindingOf)}
		}),
		Marker: i.Marker,
	}
}

// Library is the info as the library has it.
func (i LinkInfo) Library() library.LinkInfo {
	m := i.Manga
	return library.LinkInfo{
		Manga: storage.Manga{ID: m.ID, Title: m.Title, Parent: m.Parent, Dir: m.Dir, MetadataIDs: m.MetadataIDs,
			Sources:  convertSlice(m.Sources, func(s MangaSource) storage.Source { return storage.Source(s) }),
			Chapters: m.Chapters, Size: m.Size, Latest: m.Latest, LastDownload: m.LastDownload, StartDate: m.StartDate, EndDate: m.EndDate,
			Status: m.Status, StatusUpdated: m.StatusUpdated, Hold: m.Hold, NewProvider: m.NewProvider},
		Sources: convertSlice(i.Sources, func(s LinkSource) library.LinkSource {
			return library.LinkSource{Code: s.Code, Library: s.Library, Marker: s.Marker, Tag: s.Tag, Bindings: StorageBindings(s.Bindings)}
		}),
		Marker: i.Marker,
	}
}
