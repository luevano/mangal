package health

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

type dex struct{ info mangadata.MangaInfo }

func (m dex) String() string                { return m.info.Title }
func (m dex) Info() mangadata.MangaInfo     { return m.info }
func (m dex) Metadata() metadata.Metadata   { return nil }
func (m dex) SetMetadata(metadata.Metadata) {}

func dexManga(id, title string) mangadata.Manga {
	return dex{mangadata.MangaInfo{ID: id, Title: title}}
}

// TestSourcesByAniList: L14 lists the sourceless mangas MangaDex has (one summary to link
// them) and doesn't (one summary), M3 the picks the search saved, with a command each.
func TestSourcesByAniList(t *testing.T) {
	c := newChecker(t)
	// a third without a source
	if err := c.Library.RememberMangaDir("/dl/mango-mangaplus", "Kagurabachi", libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{al("153406")}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Library.RecordDownload("/dl/mango-mangaplus", "Kagurabachi", storage.Download{Path: "/dl/mango-mangaplus/Kagurabachi/1.cbz", MangaTitle: "Kagurabachi", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	// a fourth, its folder under another provider's directory than MangaDex's
	if err := c.Library.RememberMangaDir("/dl/mango-mangaplus", "Sakamoto Days", libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{al("131442")}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Library.RecordDownload("/dl/mango-mangaplus", "Sakamoto Days", storage.Download{Path: "/dl/mango-mangaplus/Sakamoto Days/1.cbz", MangaTitle: "Sakamoto Days", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	mangas, err := c.Library.Mangas()
	if err != nil {
		t.Fatal(err)
	}
	var sourceless []storage.Manga
	for _, m := range mangas {
		if len(m.Sources) == 0 && library.AniListOf(m) != "" {
			sourceless = append(sourceless, m)
		}
	}
	if len(sourceless) < 4 {
		t.Fatalf("%d sourceless mangas", len(sourceless))

	}
	provider := libmangal.ProviderInfo{ID: "mango-mangadex"}
	c.FindSources = func(_ context.Context, ms []storage.Manga) ([]library.SourceFind, error) {
		var finds []library.SourceFind
		for _, m := range ms {
			if len(m.Sources) != 0 || library.AniListOf(m) == "" {
				continue
			}
			f := library.SourceFind{Manga: m, AniList: library.AniListOf(m), Provider: provider}
			switch m.ID {
			case sourceless[0].ID:
				f.Found = []mangadata.Manga{dexManga("one", "One")}
			case sourceless[1].ID:
				f.Found = []mangadata.Manga{dexManga("a", "A"), dexManga("b", "A (Colored)")}
				p, err := c.Library.SetLinkPick(storage.LinkPick{Manga: m.ID, Source: storage.PickSource, AniList: f.AniList,
					Candidates: []storage.LinkCandidate{{ID: "a", From: provider.ID, Title: "A", Chapters: 10, Language: "en"}, {ID: "b", From: provider.ID, Title: "A (Colored)", Hint: "official colored", Chapters: 5, Language: "en"}}})
				if err != nil {
					return nil, err
				}
				f.Pick = &p
			case sourceless[3].ID:
				f.Found, f.Elsewhere = []mangadata.Manga{dexManga("s", "Sakamoto Days")}, "mango-mangaplus"
			}
			finds = append(finds, f)
		}
		return finds, nil
	}
	report, err := c.Run(context.Background(), Options{Network: true, Only: []string{"L14", "M3"}})
	if err != nil {
		t.Fatal(err)
	}
	var link, none, pick Finding
	for _, f := range report.Findings {
		switch {
		case f.Check == "L14" && f.Part == "link":
			link = f
		case f.Check == "L14" && f.Part == "none":
			none = f
		case f.Check == "M3" && f.Part == "pick-source":
			pick = f
		}
	}
	if len(link.Items) != 1 || link.Fix.Action == nil || !slices.Equal(link.Fix.Action.Mangas, []int64{sourceless[0].ID}) || steps(link)[0] != "sources" {
		t.Errorf("link %+v", link)
	}
	if item := link.Items[0]; item.Fix.Action.Kind != ActionSources || !strings.HasSuffix(steps(item)[0], "provider=mango-mangadex manga_id=one") {
		t.Errorf("link item %+v", item)
	}
	if len(none.Items) != len(sourceless)-2 || !strings.Contains(none.Items[0].Message, "no MangaDex manga with AniList") {
		t.Errorf("none %+v", none)
	}
	// its folder under another provider's: linked on its own, the folder moving
	if i := slices.IndexFunc(none.Items, func(f Finding) bool { return f.Subject.ID == sourceless[3].ID }); i < 0 ||
		none.Items[i].Fix.Action == nil || none.Items[i].Fix.Action.Kind != ActionSources || none.Items[i].Fix.Action.Manga != sourceless[3].ID ||
		!strings.HasSuffix(steps(none.Items[i])[0], "provider=mango-mangadex manga_id=s") {
		t.Errorf("elsewhere %+v", none.Items)
	}
	if pick.Subject.ID != sourceless[1].ID || !slices.Equal(pick.Fix.Action.IDs, []string{"a", "b"}) || len(pick.Fix.Steps) != 3 ||
		!strings.Contains(pick.Details[1], "official colored, 5 chapters (en)") || !hasStep(pick, fmt.Sprintf("dismiss-pick manga=%d source=%s", pick.Subject.ID, storage.PickSource)) {
		t.Errorf("pick %+v", pick)
	}
	// offline, the saved pick only
	offline, err := c.Run(context.Background(), Options{Only: []string{"M3"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := find(offline, want{check: "M3", kind: "manga", id: sourceless[1].ID, message: "pick one"}); !ok {
		t.Error("pick not shown offline")
	}
}
