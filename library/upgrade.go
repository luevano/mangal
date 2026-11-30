package library

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// An upgrade kind is something the chapter metadata schema (storage.ChapterSchema) has
// that a chapter recorded before lacks. Only a real gain is a kind: a chapter that would
// only get a newer writer or schema number is up to date, and a file is rewritten only
// for a kind that changes it (File).
const (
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
	ID         int64            `json:"id"`
	Title      string           `json:"title"`
	Chapters   []ChapterUpgrade `json:"chapters"`
	Unfillable []float32        `json:"unfillable,omitempty"`
}

// Kinds counts the manga's chapters per kind.
func (m MangaUpgrade) Kinds() map[string]int {
	out := map[string]int{}
	for _, ch := range m.Chapters {
		for _, c := range ch.Changes {
			out[c.Kind]++
		}
	}
	return out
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
	// Unfillable are the chapters that can't get a provider manga (mangas without a source).
	Unfillable int `json:"unfillable,omitempty"`
}

// PlanUpgrade is what the library mangas' chapters lack of the chapter metadata schema.
func PlanUpgrade(lib storage.Library, mangas []storage.Manga) (UpgradePlan, error) {
	plan := UpgradePlan{Schema: storage.ChapterSchema}
	counts := map[string]*KindCount{}
	for _, m := range mangas {
		downloads, err := lib.Downloads(m.ID)
		if err != nil {
			return plan, err
		}
		mu := MangaUpgrade{ID: m.ID, Title: m.Title}
		for _, d := range downloads {
			var changes []FieldChange
			if d.Provider == "" || d.MangaID == "" {
				if len(m.Sources) == 0 {
					mu.Unfillable = append(mu.Unfillable, d.Chapter)
				} else {
					src := m.Sources[0]
					if i := slices.IndexFunc(m.Sources, func(s storage.Source) bool { return s.Provider == d.Provider }); i >= 0 {
						src = m.Sources[i]
					}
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
		for kind, n := range mu.Kinds() {
			c := counts[kind]
			if c == nil {
				c = &KindCount{Kind: kind, What: UpgradeWhat(kind)}
				counts[kind] = c
			}
			c.Chapters += n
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
// kind rewrites files yet): nothing needs undoing, a chapter keeps its writer.
func ApplyUpgrade(fsys afero.Fs, lib storage.Library, plan UpgradePlan, onProgress func(Progress)) error {
	for _, m := range plan.Mangas {
		kinds := m.Kinds()
		if kinds[UpgradeOrigin] > 0 {
			if err := lib.FillOrigins(m.ID); err != nil {
				return err
			}
		}
		for i, ch := range m.Chapters {
			report(onProgress, Progress{Phase: "upgrading the chapters", Done: i + 1, Total: len(m.Chapters), Item: m.Title})
			for _, c := range ch.Changes {
				switch c.Kind {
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
