package core

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/template"
)

// testSourceCore is testCore with David's templates: the folder named from the metadata
// ({{ .Metadata.String }}), the provider's title without it, provider directories by id.
func testSourceCore(t *testing.T, providerDirs bool) (*Core, string) {
	t.Helper()
	c, root := testCore(t)
	env := c.env
	env.ProviderDirs = func() bool { return providerDirs }
	env.ProviderName = func(p libmangal.ProviderInfo) string { return p.ID }
	env.MangaName = template.MangaWith(`{{ .Metadata.String | sanitize }}`, `{{ .Manga.Title | sanitize }}`)
	claymore := &mangadata.Metadata{EnglishTitle: "Claymore", AuthorList: []string{"Norihiro Yagi"}, DateStart: metadata.Date{Year: 2001, Month: 5, Day: 1},
		PublicationStatus: metadata.StatusFinished, ProviderID: "30583", ProviderIDCode: string(metadata.IDCodeAnilist)}
	env.Metadata = func(_ context.Context, ids []metadata.ID) (metadata.Metadata, error) {
		for _, id := range ids {
			if id.Raw == "30583" {
				return claymore, nil
			}
		}
		return nil, nil
	}
	c, err := New(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	return c, root
}

// sourceManga is a library manga in root/dir from provider, its folder's marker bound to
// AniList al ("" none).
func sourceManga(t *testing.T, c *Core, dir, provider, id, title, al string) int64 {
	t.Helper()
	info := libmangal.MangaDirInfo{Provider: provider, Manga: mangadata.MangaInfo{ID: id, Title: title}}
	if al != "" {
		info.MetadataIDs = []metadata.ID{{Raw: al, Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}
	}
	m := addManga(t, c, dir, provider, id, title, 1)
	if err := libmangal.WriteMangaDirInfo(c.env.FS, filepath.Join(c.env.Root(), dir), info, 0o644); err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func reasonCodes(o *library.Outcome) []string {
	if o == nil {
		return nil
	}
	var codes []string
	for _, r := range o.Reasons {
		codes = append(codes, r.Code)
	}
	return codes
}

func TestOutcomeKeys(t *testing.T) {
	for got, want := range map[string]string{
		library.KeyProviderDirs:      config.Download.Provider.CreateDir.Key,
		library.KeyProviderName:      config.Download.Provider.NameTemplate.Key,
		library.KeyMangaName:         config.Download.Manga.NameTemplate.Key,
		library.KeyMangaNameFallback: config.Download.Manga.NameTemplateFallback.Key,
	} {
		if got != want {
			t.Errorf("%s isn't the config's %s", got, want)
		}
	}
}

// TestChangeSource: David's three examples (2026-12-18).
func TestChangeSource(t *testing.T) {
	ctx := context.Background()
	plus := libmangal.ProviderInfo{ID: "mango-mangaplus", Name: "MangaPlus"}
	dex := libmangal.ProviderInfo{ID: "mango-mangadex", Name: "MangaDex"}

	t.Run("metadata names it", func(t *testing.T) {
		c, root := testSourceCore(t, true)
		from := filepath.Join("mango-mangadex", "Claymore (2001) [alid-30583]")
		id := sourceManga(t, c, from, dex.ID, "cm", "Claymore", "30583")
		p, err := c.Changes.Plan(ctx, MoveReq{Manga: id, Provider: plus, To: &testManga{mangadata.MangaInfo{ID: "100", Title: "Claymore"}}})
		if err != nil {
			t.Fatal(err)
		}
		mp := p.Detail.(library.MovePlan)
		want := filepath.Join(root, "mango-mangaplus", "Claymore (2001) [alid-30583]")
		if mp.Dir != want || mp.Outcome.ProviderDir != "mango-mangaplus" || mp.Outcome.Metadata == nil || mp.Outcome.Metadata.Raw != "30583" ||
			!slices.Equal(reasonCodes(mp.Outcome), []string{library.ReasonProviderDir, library.ReasonProviderName, library.ReasonNameMetadata}) {
			t.Fatalf("plan %s %+v", mp.Dir, mp.Outcome)
		}
		if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(want, "[0001.0] Chapter 1.cbz")) {
			t.Fatal("not moved")
		}
		undoLast(t, c)
		if !exists(filepath.Join(root, from, "[0001.0] Chapter 1.cbz")) {
			t.Fatal("not undone")
		}
		if m, _ := c.Library.Manga(ctx, id); len(m.Sources) != 1 || m.Sources[0].Provider != dex.ID {
			t.Errorf("sources after undo %+v", m.Sources)
		}
	})

	t.Run("no metadata: the provider's title", func(t *testing.T) {
		c, root := testSourceCore(t, true)
		id := sourceManga(t, c, filepath.Join("mango-mangaplus", "Chainsaw Man"), plus.ID, "cs", "Chainsaw Man", "")
		// the old Full means the same
		for _, full := range []bool{false, true} {
			p, err := c.Changes.Plan(ctx, MoveReq{Manga: id, Provider: dex, To: &testManga{mangadata.MangaInfo{ID: "a1", Title: "Chainsaw Man (Official Colored)"}}, Full: full})
			if err != nil {
				t.Fatal(err)
			}
			mp := p.Detail.(library.MovePlan)
			if mp.Dir != filepath.Join(root, "mango-mangadex", "Chainsaw Man (Official Colored)") || mp.Title != "Chainsaw Man (Official Colored)" || mp.Outcome.Metadata != nil ||
				!slices.Equal(reasonCodes(mp.Outcome), []string{library.ReasonProviderDir, library.ReasonProviderName, library.ReasonNameFallback}) {
				t.Fatalf("plan %s %q %+v", mp.Dir, mp.Title, mp.Outcome)
			}
		}
		// source only, for scripts: the name and title stay
		p, err := c.Changes.Plan(ctx, MoveReq{Manga: id, Provider: dex, To: &testManga{mangadata.MangaInfo{ID: "a1", Title: "Chainsaw Man (Official Colored)"}}, SourceOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		if mp := p.Detail.(library.MovePlan); mp.Dir != filepath.Join(root, "mango-mangadex", "Chainsaw Man") || mp.Title != "Chainsaw Man" ||
			!slices.Contains(reasonCodes(mp.Outcome), library.ReasonSourceOnly) {
			t.Fatalf("source only %s %q %+v", mp.Dir, mp.Title, mp.Outcome)
		}
	})

	t.Run("no provider directories", func(t *testing.T) {
		c, root := testSourceCore(t, false)
		id := sourceManga(t, c, "Claymore (2001) [alid-30583]", dex.ID, "cm", "Claymore", "30583")
		p, err := c.Changes.Plan(ctx, MoveReq{Manga: id, Provider: plus, To: &testManga{mangadata.MangaInfo{ID: "100", Title: "Claymore"}}})
		if err != nil {
			t.Fatal(err)
		}
		mp := p.Detail.(library.MovePlan)
		if mp.Dir != mp.From || mp.From != filepath.Join(root, "Claymore (2001) [alid-30583]") || mp.Outcome.ProviderDir != "" ||
			!slices.Equal(reasonCodes(mp.Outcome), []string{library.ReasonNoProviderDir, library.ReasonNameMetadata}) {
			t.Fatalf("plan %s %+v", mp.Dir, mp.Outcome)
		}
		if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
			t.Fatal(err)
		}
		if info, err := libmangal.ReadMangaDirInfo(c.env.FS, mp.From); err != nil || info.Provider != plus.ID {
			t.Errorf("marker %+v %v", info, err)
		}
		undoLast(t, c)
		if info, err := libmangal.ReadMangaDirInfo(c.env.FS, mp.From); err != nil || info.Provider != dex.ID {
			t.Errorf("marker after undo %+v %v", info, err)
		}
	})
}
