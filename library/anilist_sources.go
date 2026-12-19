package library

import (
	"context"
	"github.com/luevano/mangal/v5/i18n"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

// SourceFinder finds a provider's manga (MangaDex's) for the library mangas without a
// source by their AniList id: a search of their titles, of the results only those whose
// own AniList link is the manga's. One is the manga's source to link, several a pick
// (saved, storage.PickSource), never chosen.
type SourceFinder struct {
	Library storage.Library
	// Search searches the provider (its throttle applies).
	Search func(ctx context.Context, query string) (libmangal.ProviderInfo, []mangadata.Manga, error)
	// Chapters counts the chapters of the provider's manga with the id (in Language), for
	// a pick's candidates; nil leaves them out.
	Chapters func(ctx context.Context, id string) (int, error)
	Language string
	// InPlace says the manga's folder is in the provider's directory, so linking it moves
	// no folder to another provider's (David, 2026-12-01: only those link by themselves);
	// nil takes every one.
	InPlace func(m storage.Manga, provider libmangal.ProviderInfo) bool
	// Metadata is the cached AniList metadata of the mangas (their other titles), nil
	// searches their own title only.
	Metadata func(ctx context.Context, ids [][]metadata.ID) ([]metadata.Metadata, error)
}

// SourceFind is what the search found for a library manga without a source.
type SourceFind struct {
	Manga   storage.Manga
	AniList string
	// Provider is the provider searched, Found its mangas linked to the AniList id: one is
	// the source to link, several a pick, none nothing to link.
	Provider libmangal.ProviderInfo
	Found    []mangadata.Manga
	// Pick is the saved pick of several (Dismissed when neither was wanted), nil otherwise.
	Pick *storage.LinkPick
	// Elsewhere is the provider directory its folder is in when that isn't the provider's:
	// what was found (kept in Found) isn't linked by itself nor picked, only when the manga
	// is asked for by its id (the folder moves to the provider's).
	Elsewhere string
	// Err is why the search failed.
	Err string
}

// Match is the one manga found, nil when none or several.
func (f SourceFind) Match() mangadata.Manga {
	if len(f.Found) == 1 {
		return f.Found[0]
	}
	return nil
}

// AniListOf is the library manga's own AniList id, "" when it has none.
func AniListOf(m storage.Manga) string {
	for _, id := range m.MetadataIDs {
		if id.Code == metadata.IDCodeAnilist && id.Raw != "" {
			return id.Raw
		}
	}
	return ""
}

// Find searches the mangas without a source that have an AniList id, the others left out.
// A failed search is the manga's Err; only a cancelled ctx stops it.
func (f SourceFinder) Find(ctx context.Context, mangas []storage.Manga) ([]SourceFind, error) {
	var todo []SourceFind
	for _, m := range mangas {
		if al := AniListOf(m); len(m.Sources) == 0 && al != "" {
			todo = append(todo, SourceFind{Manga: m, AniList: al})
		}
	}
	if len(todo) == 0 {
		return nil, nil
	}
	titles := make([][]string, len(todo))
	var metas []metadata.Metadata
	if f.Metadata != nil {
		ids := make([][]metadata.ID, len(todo))
		for i, t := range todo {
			id, _ := storage.Binding{Source: metadata.IDCodeAnilist, ID: t.AniList}.MetadataID()
			ids[i] = []metadata.ID{id}
		}
		var err error
		// only cached: what's missing is searched by its own title
		if metas, err = f.Metadata(ctx, ids); err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	for i, t := range todo {
		titles[i] = []string{t.Manga.Title}
		if i < len(metas) && metas[i] != nil {
			titles[i] = append(append(titles[i], metas[i].Title()), metas[i].AlternateTitles()...)
		}
	}
	for i := range todo {
		t := &todo[i]
		report(ctx, Progress{Message: "searching by AniList id", Done: i + 1, Total: len(todo), Item: t.Manga.Title})
		if err := f.search(ctx, t, titles[i]); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			t.Err = err.Error()
			continue
		}
		if len(t.Found) != 0 && f.InPlace != nil && !f.InPlace(t.Manga, t.Provider) {
			t.Elsewhere = filepath.Base(t.Manga.Parent)
			continue
		}
		if err := f.savePick(ctx, t); err != nil {
			return nil, err
		}
	}
	return todo, nil
}

// search searches the titles in turn until one finds mangas linked to the AniList id.
func (f SourceFinder) search(ctx context.Context, t *SourceFind, titles []string) error {
	var seen []string
	for _, title := range titles {
		title = strings.TrimSpace(title)
		if title == "" || slices.Contains(seen, strings.ToLower(title)) {
			continue
		}
		seen = append(seen, strings.ToLower(title))
		info, results, err := f.Search(ctx, title)
		if err != nil {
			return err
		}
		t.Provider = info
		for _, r := range results {
			if anilistLink(r) == t.AniList && !slices.ContainsFunc(t.Found, func(m mangadata.Manga) bool { return m.Info().ID == r.Info().ID }) {
				t.Found = append(t.Found, r)
			}
		}
		if len(t.Found) != 0 {
			return nil
		}
	}
	return nil
}

// anilistLink is the AniList id the provider's manga links, "" for none.
func anilistLink(m mangadata.Manga) string {
	meta := m.Metadata()
	if meta == nil {
		return ""
	}
	for _, id := range meta.ExtraIDs() {
		if id.Code == metadata.IDCodeAnilist {
			return id.Raw
		}
	}
	return ""
}

// savePick saves the pick of several mangas found, else forgets the manga's.
func (f SourceFinder) savePick(ctx context.Context, t *SourceFind) error {
	if len(t.Found) < 2 {
		if f.Library.DB == nil {
			return nil
		}
		return f.Library.ClearLinkPick(t.Manga.ID, storage.PickSource)
	}
	pick := storage.LinkPick{Manga: t.Manga.ID, Source: storage.PickSource, AniList: t.AniList}
	for _, m := range t.Found {
		c := storage.LinkCandidate{ID: m.Info().ID, From: t.Provider.ID, Title: m.Info().Title, Hint: hint(m), Language: f.Language, Chapters: -1}
		if f.Chapters != nil {
			n, err := f.Chapters(ctx, c.ID)
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case err != nil:
				n = -1
			}
			c.Chapters = n
		}
		pick.Candidates = append(pick.Candidates, c)
	}
	t.Pick = &pick
	if f.Library.DB == nil {
		return nil
	}
	saved, err := f.Library.SetLinkPick(pick)
	t.Pick = &saved
	return err
}

// hintTags are the tags (MangaDex's) that tell versions of a manga apart.
var hintTags = []string{"Official Colored", "Fan Colored", "Doujinshi", "Oneshot", "Anthology", "Adaptation", "Web Comic"}

// hint is what tells the manga apart from its other versions, from its tags (lowercase,
// joined) or its title ("colored"), "" when nothing does.
func hint(m mangadata.Manga) string {
	var hints []string
	if meta := m.Metadata(); meta != nil {
		for _, tag := range meta.Tags() {
			if slices.ContainsFunc(hintTags, func(h string) bool { return strings.EqualFold(h, tag) }) {
				hints = append(hints, strings.ToLower(tag))
			}
		}
	}
	title := strings.ToLower(m.Info().Title)
	if len(hints) == 0 && (strings.Contains(title, "colored") || strings.Contains(title, "full color")) {
		hints = append(hints, "colored")
	}
	return strings.Join(hints, ", ")
}

// CandidateLine is a pick's candidate for people: "Title (id): colored, 120 chapters (en)".
func CandidateLine(c storage.LinkCandidate) string { return CandidateText(c).String() }

// CandidateText is CandidateLine as a message of the dictionary.
func CandidateText(c storage.LinkCandidate) i18n.Msg {
	codes := [2]string{"plan.line.candidate.chapters", "plan.line.candidate.chapters_hint"}
	switch {
	case c.Chapters < 0:
		codes = [2]string{"plan.line.candidate.not_listed", "plan.line.candidate.not_listed_hint"}
	case c.Language != "":
		codes = [2]string{"plan.line.candidate.chapters_language", "plan.line.candidate.chapters_language_hint"}
	}
	code := codes[0]
	if c.Hint != "" {
		code = codes[1]
	}
	return msg(code, "title", c.Title, "site_id", c.ID, "hint", c.Hint, "chapters", strconv.Itoa(c.Chapters), "language", c.Language)
}
