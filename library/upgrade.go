package library

import (
	"cmp"
	"context"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// An upgrade kind is something the chapter metadata schema (storage.ChapterSchema) has
// that a chapter recorded before lacks. Only a real gain is a kind: a chapter that would
// only get a newer writer or schema number is up to date, and a file is rewritten only
// for a kind that changes it (File).
const (
	// UpgradeSite: the row's provider is the one of the site it was downloaded from (its
	// chapter URL), not the folder it sits in.
	UpgradeSite = "site"
	// UpgradeOrigin: the row gets the provider manga of its library manga's source.
	UpgradeOrigin = "origin"
	// UpgradeHash: the row gets the file's content hash.
	UpgradeHash = "hash"
	// UpgradePages: the row gets what its pages are (webp, jpeg, ...).
	UpgradePages = "pages"
)

// upgradeKinds say what each kind does, in order; none rewrites files yet (schema 1).
var upgradeKinds = []struct {
	id, what string
	file     bool
}{
	{UpgradeSite, "db records the provider of the site it came from", false},
	{UpgradeOrigin, "db fills the provider manga", false},
	{UpgradeHash, "db records the content hash", false},
	{UpgradePages, "db reads the page format", false},
}

// UpgradeWhat is what the kind does, for people.
func UpgradeWhat(kind string) string {
	for _, k := range upgradeKinds {
		if k.id == kind {
			if k.file {
				return k.what + " (file rewrite)"
			}
			return k.what + " (db only)"
		}
	}
	return kind
}

// FieldChange is a field a chapter gains: where (db or file), before and after ("" after:
// read from the file when applied).
type FieldChange struct {
	Kind   string `json:"kind"`
	Field  string `json:"field"`
	File   bool   `json:"file,omitempty"`
	Before string `json:"before"`
	After  string `json:"after,omitempty"`
}

// ChapterUpgrade is a chapter file's gains.
type ChapterUpgrade struct {
	Path    string        `json:"path"`
	Chapter float32       `json:"chapter"`
	Writer  string        `json:"writer,omitempty"`
	Changes []FieldChange `json:"changes"`
}

// MangaUpgrade is a library manga's chapters to upgrade (only those), and the chapters
// that can't be (Unfillable: no provider manga to give them, the manga has no source).
type MangaUpgrade struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	// Kinds are its chapters per kind, as ranges.
	Kinds []KindRange `json:"kinds"`
	// Chapters are nil in a summary (UpgradePlan.Summary).
	Chapters         []ChapterUpgrade `json:"chapters,omitempty"`
	Unfillable       []float32        `json:"unfillable,omitempty"`
	UnfillableRanges string           `json:"unfillable_ranges,omitempty"`
	// NoSourceID are the Unfillable per the provider (site) they came from, "" unknown.
	NoSourceID []ProviderRange `json:"no_source_id,omitempty"`
}

// ProviderRange is how many chapters of a manga came from a provider, which as ranges.
type ProviderRange struct {
	Provider string `json:"provider"`
	Chapters int    `json:"chapters"`
	Ranges   string `json:"ranges"`
	// NotInstalled is true when the provider isn't installed: they can't get a manga id.
	NotInstalled bool `json:"not_installed,omitempty"`
	// Gone is true for the chapters their site no longer has (storage.OriginGone): moving
	// the manga to another provider fixes them, not a manga id.
	Gone bool `json:"gone,omitempty"`
}

// KindRange is how many chapters of a manga a kind upgrades, which as ranges (1-198, 200.5).
type KindRange struct {
	Kind     string `json:"kind"`
	What     string `json:"what"`
	Chapters int    `json:"chapters"`
	Ranges   string `json:"ranges"`
}

// kindChapters are the manga's chapter numbers per kind.
func (m MangaUpgrade) kindChapters() map[string][]float32 {
	out := map[string][]float32{}
	for _, ch := range m.Chapters {
		for _, c := range ch.Changes {
			out[c.Kind] = append(out[c.Kind], ch.Chapter)
		}
	}
	return out
}

// ChaptersLabel is Ranges' ranges after their word: "chapter 117" for one chapter,
// "chapters 1-79, 117" for more.
func ChaptersLabel(ranges string) string { return ChaptersMsg(ranges).String() }

// ChaptersMsg is ChaptersLabel as a message (args: ranges).
func ChaptersMsg(ranges string) i18n.Msg {
	code := "library.chapters_label.several"
	if _, err := strconv.ParseFloat(ranges, 32); err == nil {
		code = "library.chapters_label.single"
	}
	return i18n.Msg{Code: code, Args: map[string]string{"ranges": ranges}}
}

// ChaptersArgs sets args' chapters to ChaptersLabel, with its code nested (chapters_code
// and ranges).
func ChaptersArgs(args map[string]string, ranges string) map[string]string {
	m := ChaptersMsg(ranges)
	args["chapters"], args["chapters_code"], args["ranges"] = m.String(), m.Code, ranges
	return args
}

// Ranges are the chapter numbers as ranges of consecutive whole numbers, the extras (12.5)
// inside one counted with it, the others on their own: "1-79 (+12 extras), 85.5, 200".
func Ranges(numbers []float32) string {
	numbers = slices.Clone(numbers)
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	var whole, extra []float32
	for _, n := range numbers {
		if n == float32(math.Trunc(float64(n))) {
			whole = append(whole, n)
		} else {
			extra = append(extra, n)
		}
	}
	type run struct {
		from, to float32
		extras   int
	}
	var runs []run
	for i := 0; i < len(whole); {
		j := i
		for j+1 < len(whole) && whole[j+1] == whole[j]+1 {
			j++
		}
		runs = append(runs, run{from: whole[i], to: whole[j]})
		i = j + 1
	}
	var parts []struct {
		at   float32
		text string
	}
	for _, e := range extra {
		floor := float32(math.Trunc(float64(e)))
		if i := slices.IndexFunc(runs, func(r run) bool { return r.from < r.to && floor >= r.from && floor <= r.to }); i >= 0 {
			runs[i].extras++
			continue
		}
		parts = append(parts, struct {
			at   float32
			text string
		}{e, stringutil.FormatFloat32(e)})
	}
	for _, r := range runs {
		text := stringutil.FormatFloat32(r.from)
		if r.to > r.from {
			text += "-" + stringutil.FormatFloat32(r.to)
		}
		if r.extras > 0 {
			text += fmt.Sprintf(" (+%s)", stringutil.Quantify(r.extras, "extra", "extras"))
		}
		parts = append(parts, struct {
			at   float32
			text string
		}{r.from, text})
	}
	slices.SortFunc(parts, func(a, b struct {
		at   float32
		text string
	}) int {
		return cmp.Compare(a.at, b.at)
	})
	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.text
	}
	return strings.Join(texts, ", ")
}

// KindCount is how many chapters of how many mangas a kind upgrades.
type KindCount struct {
	Kind     string `json:"kind"`
	What     string `json:"what"`
	File     bool   `json:"file,omitempty"`
	Chapters int    `json:"chapters"`
	Mangas   int    `json:"mangas"`
}

// UpgradePlan is what an upgrade would do (or did, applied).
type UpgradePlan struct {
	Schema int            `json:"schema"`
	Kinds  []KindCount    `json:"kinds"`
	Mangas []MangaUpgrade `json:"mangas"`
	// UpToDate are the mangas with nothing to gain.
	UpToDate int `json:"up_to_date"`
	// Unfillable are the chapters that can't get a provider manga: their manga has no source
	// on the provider they came from (no source id).
	Unfillable int `json:"unfillable,omitempty"`
}

// Summary is the plan without each manga's chapters (their kinds' ranges stay).
func (p UpgradePlan) Summary() UpgradePlan {
	p.Mangas = slices.Clone(p.Mangas)
	for i := range p.Mangas {
		p.Mangas[i].Chapters = nil
	}
	return p
}

// ChapterCount is how many chapters the plan upgrades.
func (p UpgradePlan) ChapterCount() int {
	n := 0
	for _, m := range p.Mangas {
		n += len(m.Chapters)
	}
	return n
}

// SiteProviders maps a chapter URL to the provider whose site it is (its website, mirrors
// and old ones), "" for none of them.
func SiteProviders(loaders []libmangal.ProviderLoader) func(chapterURL string) string {
	hosts := map[string]string{}
	add := func(id, site string) {
		if u, err := url.Parse(site); err == nil && u.Host != "" {
			hosts[strings.TrimPrefix(u.Host, "www.")] = id
		}
	}
	for _, l := range loaders {
		info := l.Info()
		add(info.ID, info.Website)
		for _, m := range info.Mirrors {
			add(info.ID, m)
		}
		for _, old := range OldInfos(info) {
			add(info.ID, old.Website)
		}
	}
	return func(chapterURL string) string {
		u, err := url.Parse(chapterURL)
		if err != nil {
			return ""
		}
		return hosts[strings.TrimPrefix(u.Host, "www.")]
	}
}

// PlanUpgrade is what the library mangas' chapters lack of the chapter metadata schema;
// siteProvider (SiteProviders, nil for none) tells a chapter's provider by its URL.
func PlanUpgrade(lib storage.Library, mangas []storage.Manga, siteProvider func(string) string) (UpgradePlan, error) {
	plan := UpgradePlan{Schema: storage.ChapterSchema, Kinds: []KindCount{}, Mangas: []MangaUpgrade{}}
	counts := map[string]*KindCount{}
	for _, m := range mangas {
		downloads, err := lib.Downloads(m.ID)
		if err != nil {
			return plan, err
		}
		mu := MangaUpgrade{ID: m.ID, Title: m.Title, Kinds: []KindRange{}}
		noID, gone := map[string][]float32{}, map[string][]float32{}
		for _, d := range downloads {
			var changes []FieldChange
			// the chapter keeps the provider it came from; the folder follows the manga's current source
			provider := d.Provider
			if siteProvider != nil {
				if p := siteProvider(d.ChapterURL); p != "" && p != d.Provider {
					provider = p
					after := p
					if i := slices.IndexFunc(m.Sources, func(s storage.Source) bool { return s.Provider == p }); i >= 0 {
						after += " " + m.Sources[i].MangaID
					}
					changes = append(changes, FieldChange{Kind: UpgradeSite, Field: "provider", Before: d.Provider + " " + d.MangaID, After: after})
				}
			}
			if provider == d.Provider && (d.Provider == "" || d.MangaID == "") {
				i := slices.IndexFunc(m.Sources, func(s storage.Source) bool { return d.Provider == "" || s.Provider == d.Provider })
				if i < 0 {
					mu.Unfillable = append(mu.Unfillable, d.Chapter)
					if d.OriginNote == storage.OriginGone {
						gone[d.Provider] = append(gone[d.Provider], d.Chapter)
					} else {
						noID[d.Provider] = append(noID[d.Provider], d.Chapter)
					}
				} else {
					src := m.Sources[i]
					changes = append(changes, FieldChange{Kind: UpgradeOrigin, Field: "provider manga", Before: d.Provider + " " + d.MangaID, After: src.Provider + " " + src.MangaID})
				}
			}
			if d.Hash == "" {
				changes = append(changes, FieldChange{Kind: UpgradeHash, Field: "hash"})
			}
			if d.PageFormatMTime == 0 {
				changes = append(changes, FieldChange{Kind: UpgradePages, Field: "page format", Before: d.PageFormat})
			}
			if len(changes) > 0 {
				mu.Chapters = append(mu.Chapters, ChapterUpgrade{Path: d.Path, Chapter: d.Chapter, Writer: d.Writer, Changes: changes})
			}
		}
		plan.Unfillable += len(mu.Unfillable)
		if len(mu.Chapters) == 0 && len(mu.Unfillable) == 0 {
			plan.UpToDate++
			continue
		}
		mu.UnfillableRanges = Ranges(mu.Unfillable)
		for _, p := range slices.Sorted(maps.Keys(noID)) {
			mu.NoSourceID = append(mu.NoSourceID, ProviderRange{Provider: p, Chapters: len(noID[p]), Ranges: Ranges(noID[p])})
		}
		for _, p := range slices.Sorted(maps.Keys(gone)) {
			mu.NoSourceID = append(mu.NoSourceID, ProviderRange{Provider: p, Chapters: len(gone[p]), Ranges: Ranges(gone[p]), Gone: true})
		}
		byKind := mu.kindChapters()
		for _, k := range upgradeKinds {
			numbers := byKind[k.id]
			if len(numbers) == 0 {
				continue
			}
			mu.Kinds = append(mu.Kinds, KindRange{Kind: k.id, What: UpgradeWhat(k.id), Chapters: len(numbers), Ranges: Ranges(numbers)})
			c := counts[k.id]
			if c == nil {
				c = &KindCount{Kind: k.id, What: UpgradeWhat(k.id)}
				counts[k.id] = c
			}
			c.Chapters += len(numbers)
			c.Mangas++
		}
		plan.Mangas = append(plan.Mangas, mu)
	}
	for _, k := range upgradeKinds {
		if c := counts[k.id]; c != nil {
			c.File = k.file
			plan.Kinds = append(plan.Kinds, *c)
		}
	}
	// the most to do first
	slices.SortStableFunc(plan.Mangas, func(a, b MangaUpgrade) int { return cmp.Compare(len(b.Chapters), len(a.Chapters)) })
	return plan, nil
}

// ApplyUpgrade gives the planned chapters what they lack. Only the database changes (no
// kind rewrites files yet), a chapter keeps its writer.
func ApplyUpgrade(ctx context.Context, fsys afero.Fs, lib storage.Library, plan UpgradePlan) error {
	for _, m := range plan.Mangas {
		if len(m.kindChapters()[UpgradeOrigin]) > 0 {
			if err := lib.FillOrigins(m.ID); err != nil {
				return err
			}
		}
		for i, ch := range m.Chapters {
			report(ctx, Progress{Message: "upgrading the chapters", Done: i + 1, Total: len(m.Chapters), Item: m.Title})
			for _, c := range ch.Changes {
				switch c.Kind {
				case UpgradeSite:
					provider, mangaID, _ := strings.Cut(c.After, " ")
					if err := lib.SetOrigin(ch.Path, provider, mangaID); err != nil {
						return err
					}
				case UpgradeHash:
					h, err := HashFile(fsys, ch.Path)
					if err != nil {
						return fmt.Errorf("upgrade %s: %w", ch.Path, err)
					}
					if err := lib.SetHash(ch.Path, h.Hash, h.Size, h.MTime, time.Time{}); err != nil {
						return err
					}
				case UpgradePages:
					s := Scanner{FS: fsys, Library: lib}
					info, err := fsys.Stat(ch.Path)
					if err != nil {
						return fmt.Errorf("upgrade %s: %w", ch.Path, err)
					}
					if err := lib.SetPageFormat(ch.Path, s.pageFormat(ch.Path), info.ModTime().Unix()); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
