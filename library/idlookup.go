package library

import (
	"cmp"
	"maps"
	"slices"

	"github.com/luevano/mangal/v5/storage"
)

// IDLookupPlan are the chapters without a provider manga id whose library manga has no
// source on their provider (an upgrade can't give them one), by provider: their sites
// can tell the manga of each chapter by its URL (libmangal.MangaIDByChapterURLProvider).
type IDLookupPlan struct {
	Chapters  int           `json:"chapters"`
	Providers []ProviderIDs `json:"providers"`
}

// ProviderIDs are a provider's chapters to look up.
type ProviderIDs struct {
	Provider string            `json:"provider"`
	Chapters int               `json:"chapters"`
	Mangas   int               `json:"mangas"`
	Items    []IDLookupChapter `json:"items,omitempty"`
	// CantLookUp is why its site can't be asked (CantNotInstalled, CantUnsupported), ""
	// when it can.
	CantLookUp string `json:"cant_look_up,omitempty"`
}

// Why a provider's chapters can't be looked up (ProviderIDs.CantLookUp).
const (
	CantNotInstalled = "not_installed"
	// CantUnsupported: the provider has no way to find a manga from a chapter's URL
	CantUnsupported = "unsupported"
)

// IDLookupChapter is a chapter to look up.
type IDLookupChapter struct {
	Path       string  `json:"path"`
	ChapterURL string  `json:"chapter_url"`
	Manga      int64   `json:"manga"`
	Title      string  `json:"title"`
	Chapter    float32 `json:"chapter"`
}

// PlanIDLookup is what the mangas' chapters an id lookup is for, only the providers'
// when providers isn't empty; not the chapters an earlier one found gone from their site.
func PlanIDLookup(lib storage.Library, mangas []storage.Manga, providers []string) (IDLookupPlan, error) {
	plan := IDLookupPlan{Providers: []ProviderIDs{}}
	by := map[string]*ProviderIDs{}
	for _, m := range mangas {
		downloads, err := lib.Downloads(m.ID)
		if err != nil {
			return plan, err
		}
		seen := map[string]bool{}
		for _, d := range downloads {
			// a chapter its site no longer has isn't asked again (health L12 says so)
			if d.MangaID != "" || d.Provider == "" || d.ChapterURL == "" || d.OriginNote == storage.OriginGone ||
				(len(providers) != 0 && !slices.Contains(providers, d.Provider)) ||
				slices.ContainsFunc(m.Sources, func(s storage.Source) bool { return s.Provider == d.Provider }) {
				continue
			}
			p := by[d.Provider]
			if p == nil {
				p = &ProviderIDs{Provider: d.Provider}
				by[d.Provider] = p
			}
			if !seen[d.Provider] {
				seen[d.Provider] = true
				p.Mangas++
			}
			p.Chapters++
			p.Items = append(p.Items, IDLookupChapter{Path: d.Path, ChapterURL: d.ChapterURL, Manga: m.ID, Title: m.Title, Chapter: d.Chapter})
			plan.Chapters++
		}
	}
	for _, id := range slices.Sorted(maps.Keys(by)) {
		plan.Providers = append(plan.Providers, *by[id])
	}
	slices.SortStableFunc(plan.Providers, func(a, b ProviderIDs) int { return cmp.Compare(b.Chapters, a.Chapters) })
	return plan, nil
}

// Summary is the plan without its chapters.
func (p IDLookupPlan) Summary() IDLookupPlan {
	s := IDLookupPlan{Chapters: p.Chapters, Providers: make([]ProviderIDs, len(p.Providers))}
	for i, pr := range p.Providers {
		pr.Items = nil
		s.Providers[i] = pr
	}
	return s
}
