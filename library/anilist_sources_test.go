package library

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

type dexManga struct {
	info mangadata.MangaInfo
	meta metadata.Metadata
}

func (m *dexManga) String() string                     { return m.info.Title }
func (m *dexManga) Info() mangadata.MangaInfo          { return m.info }
func (m *dexManga) Metadata() metadata.Metadata        { return m.meta }
func (m *dexManga) SetMetadata(meta metadata.Metadata) { m.meta = meta }

// newDexManga is a MangaDex manga linking the AniList id (none when "").
func newDexManga(id, title, anilist string, tags ...string) mangadata.Manga {
	meta := &mangadata.Metadata{EnglishTitle: title, TagList: tags}
	if anilist != "" {
		meta.OtherIDs = []metadata.ID{{Raw: anilist, Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist}}
	}
	return &dexManga{info: mangadata.MangaInfo{ID: id, Title: title}, meta: meta}
}

// adopted is a library manga without a source (an adopted folder) with the AniList id.
func adopted(t *testing.T, lib storage.Library, dir, title, anilist string) storage.Manga {
	t.Helper()
	ids := []metadata.ID{{Raw: anilist, Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist}}
	if err := lib.RememberMangaDir("/dl/mango-mangadex", dir, libmangal.MangaDirInfo{MetadataIDs: ids}); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordDownload("/dl/mango-mangadex", dir, storage.Download{Path: "/dl/mango-mangadex/" + dir + "/1.cbz", MangaTitle: title, Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.DB.Exec(`UPDATE library_mangas SET title = ? WHERE dir = ?`, title, dir); err != nil {
		t.Fatal(err)
	}
	m, ok, err := lib.MangaByFolder("/dl/mango-mangadex", dir)
	if err != nil || !ok {
		t.Fatalf("%s: %v", dir, err)
	}
	if len(m.Sources) != 0 || AniListOf(m) != anilist {
		t.Fatalf("not adopted: %+v", m)
	}
	return m
}

// TestFindSources: one manga with the AniList id is the match, several a pick (saved),
// none nothing; a manga with another AniList id never counts.
func TestFindSources(t *testing.T) {
	ctx := context.Background()
	lib := newLibrary(t)
	one := adopted(t, lib, "Kagurabachi", "Kagurabachi", "153406")
	two := adopted(t, lib, "Dandadan", "Dandadan", "132029")
	none := adopted(t, lib, "Obscure", "Obscure", "1")
	failing := adopted(t, lib, "Failing", "Failing", "2")
	results := map[string][]mangadata.Manga{
		// a wrong AniList id is ignored, so is a manga without one
		"Kagurabachi": {newDexManga("k", "Kagurabachi", "153406"), newDexManga("k2", "Kagurabachi Fan", "999"), newDexManga("k3", "Kagura", "")},
		"Dandadan":    {newDexManga("d", "Dandadan", "132029"), newDexManga("dc", "Dandadan (Official Colored)", "132029", "Official Colored")},
		// found under its AniList title only
		"Obscure Romaji": {newDexManga("x", "Other", "3")},
	}
	var asked []string
	finder := SourceFinder{
		Library: lib,
		Search: func(_ context.Context, q string) (libmangal.ProviderInfo, []mangadata.Manga, error) {
			asked = append(asked, q)
			if q == "Failing" {
				return libmangal.ProviderInfo{}, nil, errors.New("down")
			}
			return libmangal.ProviderInfo{ID: "mango-mangadex"}, results[q], nil
		},
		Chapters: func(_ context.Context, id string) (int, error) { return len(id) * 10, nil },
		Language: "en",
		Metadata: func(_ context.Context, ids [][]metadata.ID) ([]metadata.Metadata, error) {
			metas := make([]metadata.Metadata, len(ids))
			for i, id := range ids {
				if id[0].Raw == "1" {
					metas[i] = &mangadata.Metadata{RomajiTitle: "Obscure Romaji"}
				}
			}
			return metas, nil
		},
	}
	finds, err := finder.Find(ctx, []storage.Manga{one, two, none, failing})
	if err != nil {
		t.Fatal(err)
	}
	if len(finds) != 4 {
		t.Fatalf("%d finds", len(finds))
	}
	if m := finds[0].Match(); m == nil || m.Info().ID != "k" || finds[0].Pick != nil || finds[0].Provider.ID != "mango-mangadex" {
		t.Errorf("one %+v", finds[0])
	}
	p := finds[1].Pick
	if finds[1].Match() != nil || p == nil || !slices.Equal(p.IDs(), []string{"d", "dc"}) || p.AniList != "132029" {
		t.Fatalf("two %+v", finds[1])
	}
	if c := p.Candidates[1]; c.Hint != "official colored" || c.Chapters != 20 || c.Language != "en" || c.From != "mango-mangadex" ||
		CandidateLine(c) != `"Dandadan (Official Colored)" (dc): official colored, 20 chapters (en)` {
		t.Errorf("candidate %+v", c)
	}
	if saved, ok, _ := lib.LinkPick(two.ID, storage.PickSource); !ok || !slices.Equal(saved.IDs(), p.IDs()) {
		t.Errorf("not saved %+v", saved)
	}
	if len(finds[2].Found) != 0 || finds[2].Err != "" || !slices.Contains(asked, "Obscure Romaji") {
		t.Errorf("none %+v, asked %q", finds[2], asked)
	}
	if finds[3].Err == "" {
		t.Errorf("failing %+v", finds[3])
	}

	// dismissed, the same candidates stay dismissed; one left clears it
	if _, err := lib.DismissLinkPick(two.ID, storage.PickSource); err != nil {
		t.Fatal(err)
	}
	if finds, _ = finder.Find(ctx, []storage.Manga{two}); !finds[0].Pick.Dismissed {
		t.Errorf("not dismissed %+v", finds[0].Pick)
	}
	results["Dandadan"] = results["Dandadan"][:1]
	if finds, _ = finder.Find(ctx, []storage.Manga{two}); finds[0].Match() == nil {
		t.Errorf("one left %+v", finds[0])
	}
	if _, ok, _ := lib.LinkPick(two.ID, storage.PickSource); ok {
		t.Error("pick kept")
	}
	// a manga whose folder is another provider's: found, neither linked nor picked
	finder.InPlace = func(m storage.Manga, _ libmangal.ProviderInfo) bool { return m.ID != one.ID }
	if finds, _ = finder.Find(ctx, []storage.Manga{one}); finds[0].Match() != nil || finds[0].Pick != nil || finds[0].Elsewhere == "" {
		t.Errorf("elsewhere %+v", finds[0])
	}
	finder.InPlace = nil
	// a manga with a source isn't searched
	if finds, _ = finder.Find(ctx, nil); finds != nil {
		t.Errorf("nothing %+v", finds)
	}
}
