package library

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
)

// sourceNames are the metadata sources' names, the one table (client.MetadataSources
// has them from here).
var sourceNames = map[metadata.IDCode]string{
	metadata.IDCodeAnilist:      "AniList",
	metadata.IDCodeKitsu:        "Kitsu",
	metadata.IDCodeMyAnimeList:  "MyAnimeList",
	metadata.IDCodeMangaUpdates: "MangaUpdates",
}

// SourceName is the name of the metadata source with the code, the code if unknown.
func SourceName(code metadata.IDCode) string {
	if name, ok := sourceNames[code]; ok {
		return name
	}
	return string(code)
}

// DuplicateManga is a library manga of a Duplicate.
type DuplicateManga struct {
	Manga   storage.Manga
	Watched bool
}

// Duplicate is a metadata id more than one library manga has: the same manga in two
// folders, to merge.
type Duplicate struct {
	ID metadata.IDCode
	// Raw is the shared id.
	Raw string
	// Mangas are the library mangas with it, the suggested keep first: watched or linked
	// (with a source) first, then the one with more chapters.
	Mangas []DuplicateManga
}

// Keep is the suggested manga to keep.
func (d Duplicate) Keep() storage.Manga { return d.Mangas[0].Manga }

// Source is the name of the id's source.
func (d Duplicate) Source() string { return SourceName(d.ID) }

// Duplicates are the metadata ids (AniList, Kitsu, MyAnimeList) shared by library mangas:
// their own ids and their sources' bindings. AniList ones first; a Kitsu or MyAnimeList id
// of mangas an earlier one has already grouped is left out. watched tells the watched
// mangas, may be nil.
func Duplicates(mangas []storage.Manga, bindings []storage.Binding, watched func(storage.Manga) bool) []Duplicate {
	bySource := map[[2]string][]storage.Binding{}
	for _, b := range bindings {
		k := [2]string{b.Provider, b.MangaID}
		bySource[k] = append(bySource[k], b)
	}
	type key struct {
		code metadata.IDCode
		raw  string
	}
	have := map[key][]int{}
	var keys []key
	add := func(i int, code metadata.IDCode, raw string) {
		if !slices.Contains(LinkSources, code) || raw == "" {
			return
		}
		k := key{code, raw}
		if slices.Contains(have[k], i) {
			return
		}
		if len(have[k]) == 0 {
			keys = append(keys, k)
		}
		have[k] = append(have[k], i)
	}
	for i, m := range mangas {
		for _, id := range m.MetadataIDs {
			add(i, id.Code, id.Raw)
		}
		for _, src := range m.Sources {
			for _, b := range bySource[[2]string{src.Provider, src.MangaID}] {
				add(i, b.Source, b.ID)
			}
		}
	}
	slices.SortFunc(keys, func(a, b key) int {
		if c := cmp.Compare(slices.Index(LinkSources, a.code), slices.Index(LinkSources, b.code)); c != 0 {
			return c
		}
		an, aErr := strconv.Atoi(a.raw)
		bn, bErr := strconv.Atoi(b.raw)
		if aErr == nil && bErr == nil {
			return cmp.Compare(an, bn)
		}
		return cmp.Compare(a.raw, b.raw)
	})

	var dups []Duplicate
	grouped := map[[2]int64]bool{}
	for _, k := range keys {
		idx := have[k]
		if len(idx) < 2 {
			continue
		}
		d := Duplicate{ID: k.code, Raw: k.raw}
		for _, i := range idx {
			dm := DuplicateManga{Manga: mangas[i]}
			if watched != nil {
				dm.Watched = watched(mangas[i])
			}
			d.Mangas = append(d.Mangas, dm)
		}
		slices.SortStableFunc(d.Mangas, compareKeep)
		// every pair grouped already (by an AniList id) isn't news
		news := false
		for a := range d.Mangas {
			for b := a + 1; b < len(d.Mangas); b++ {
				if !grouped[pair(d.Mangas[a].Manga.ID, d.Mangas[b].Manga.ID)] {
					news = true
				}
			}
		}
		if !news {
			continue
		}
		for a := range d.Mangas {
			for b := a + 1; b < len(d.Mangas); b++ {
				grouped[pair(d.Mangas[a].Manga.ID, d.Mangas[b].Manga.ID)] = true
			}
		}
		dups = append(dups, d)
	}
	return dups
}

func pair(a, b int64) [2]int64 {
	if a > b {
		a, b = b, a
	}
	return [2]int64{a, b}
}

// compareKeep orders the mangas to keep first: watched, linked, more chapters, older.
func compareKeep(a, b DuplicateManga) int {
	rank := func(m DuplicateManga) int {
		switch {
		case m.Watched:
			return 0
		case len(m.Manga.Sources) != 0:
			return 1
		}
		return 2
	}
	if c := cmp.Compare(rank(a), rank(b)); c != 0 {
		return c
	}
	if c := cmp.Compare(b.Manga.Chapters, a.Manga.Chapters); c != 0 {
		return c
	}
	return cmp.Compare(a.Manga.ID, b.Manga.ID)
}

// DuplicateIDs are the library mangas of the duplicates, with the suggested keep of
// each (0 for a keep itself), from the first duplicate each is in.
func DuplicateIDs(dups []Duplicate) map[int64]int64 {
	ids := map[int64]int64{}
	for _, d := range dups {
		keep := d.Keep().ID
		for _, m := range d.Mangas {
			if _, ok := ids[m.Manga.ID]; ok {
				continue
			}
			if m.Manga.ID == keep {
				ids[m.Manga.ID] = 0
			} else {
				ids[m.Manga.ID] = keep
			}
		}
	}
	return ids
}

// Line describes the manga (folder relative to root): id, title, chapters, sources,
// watched, folder.
func (m DuplicateManga) Line(root string) string { return m.Text(root).String() }

// Text is Line as a message of the dictionary.
func (m DuplicateManga) Text(root string) i18n.Msg {
	var how []string
	if len(m.Manga.Sources) == 0 {
		how = append(how, i18n.T("plan.line.duplicate.no_provider", nil))
	} else {
		how = append(how, SourcesSummary(m.Manga.Sources))
	}
	if m.Watched {
		how = append(how, i18n.T("plan.line.duplicate.watched", nil))
	}
	folder := m.Manga.Path()
	if rel, err := filepath.Rel(root, folder); err == nil && root != "" && isInside(root, folder) {
		folder = rel
	}
	return msg("plan.line.duplicate.line", "manga", strconv.FormatInt(m.Manga.ID, 10), "title", m.Manga.Title, "n", strconv.Itoa(m.Manga.Chapters), "how", strings.Join(how, ", "), "folder", folder)
}
