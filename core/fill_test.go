package core

import (
	"context"
	"errors"
	"fmt"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

type (
	infoLoader   struct{ info libmangal.ProviderInfo }
	infoProvider struct {
		libmangal.Provider
		info libmangal.ProviderInfo
	}
	fillManga struct{ info mangadata.MangaInfo }
	fillVol   struct{ manga *fillManga }
	fillCh    struct {
		info mangadata.ChapterInfo
		vol  fillVol
	}
)

func (l infoLoader) String() string               { return l.info.ID }
func (l infoLoader) Info() libmangal.ProviderInfo { return l.info }
func (l infoLoader) Load(context.Context) (libmangal.Provider, error) {
	return infoProvider{info: l.info}, nil
}
func (p infoProvider) Info() libmangal.ProviderInfo { return p.info }
func (p infoProvider) SetLogger(*logger.Logger)     {}
func (m *fillManga) String() string                 { return m.info.Title }
func (m *fillManga) Info() mangadata.MangaInfo      { return m.info }
func (m *fillManga) Metadata() metadata.Metadata    { return nil }
func (m *fillManga) SetMetadata(metadata.Metadata)  {}
func (v fillVol) String() string                    { return "2" }
func (v fillVol) Info() mangadata.VolumeInfo        { return mangadata.VolumeInfo{Number: 2} }
func (v fillVol) Manga() mangadata.Manga            { return v.manga }
func (c fillCh) String() string                     { return c.info.Title }
func (c fillCh) Info() mangadata.ChapterInfo        { return c.info }
func (c fillCh) Volume() mangadata.Volume           { return c.vol }

func TestPlanFill(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	md := &fillManga{mangadata.MangaInfo{ID: "md", Title: "Dark Gathering"}}
	mp := &fillManga{mangadata.MangaInfo{ID: "mp", Title: "Dark Gathering"}}
	ch := func(m *fillManga, n float32, title, url, unavailable string) mangadata.Chapter {
		return fillCh{mangadata.ChapterInfo{Number: n, Title: title, URL: url, Unavailable: unavailable}, fillVol{m}}
	}
	providers := map[string]struct {
		manga    *fillManga
		chapters []mangadata.Chapter
	}{
		"mango-mangadex": {md, []mangadata.Chapter{
			ch(md, 1, "Lie Low", "", "retired"), ch(md, 2, "Chapter 2", "", "retired"), ch(md, 3, "Third", "", "retired"),
			ch(md, 4, "Fourth", "", "retired"), ch(md, 5, "Fifth", "", ""),
			// another group has 6
			ch(md, 6, "Sixth", "", "external"), ch(md, 6, "Sixth", "", ""),
		}},
		"mango-mangapill": {mp, []mangadata.Chapter{
			ch(mp, 1, "Chapter 1", "https://mangapill.com/1", ""), ch(mp, 2, "Second", "https://mangapill.com/2", ""),
			ch(mp, 3, "Chapter 3", "https://mangapill.com/3", "0 pages"),
		}},
	}
	env := c.env
	env.ProviderChapters = func(ctx context.Context, provider, id, query, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		p, ok := providers[provider]
		if !ok {
			return nil, nil, nil, nil, errors.New("no provider")
		}
		if id != "" && id != p.manga.info.ID || id == "" && query != "Dark Gathering" {
			t.Errorf("%s: id %q, query %q", provider, id, query)
		}
		cl, err := libmangal.NewClientContext(ctx, infoLoader{libmangal.ProviderInfo{ID: provider, Name: provider + " name", Version: "1.0.0"}}, libmangal.DefaultClientOptions())
		return cl, p.manga, p.chapters, func() {}, err
	}
	c, _ = New(ctx, env)
	folder := filepath.Join(root, "Dark Gathering")
	addManga(t, c, "Dark Gathering", "mango-mangadex", "md", "Dark Gathering", 4)

	req := FillReq{Provider: "mango-mangadex", MangaID: "md", From: RetitleFrom{Provider: "mango-mangapill"}}
	plan, err := c.PlanFill(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Folder != folder || plan.From.ID != "mango-mangapill" || plan.FromManga.ID != "mp" {
		t.Errorf("plan %+v", plan)
	}
	want := []FillChapter{{Number: 1, Title: "Lie Low", OwnTitle: "Lie Low", FromTitle: "Chapter 1", FromPlain: true, URL: "https://mangapill.com/1", Volume: 2},
		{Number: 2, Title: "Second", OwnTitle: "Chapter 2", FromTitle: "Second", URL: "https://mangapill.com/2", Volume: 2}}
	if len(plan.Found) != 2 || plan.Found[0] != want[0] || plan.Found[1] != want[1] {
		t.Errorf("found %+v", plan.Found)
	}
	if len(plan.NotFound) != 1 || plan.NotFound[0].Number != 3 || len(plan.Downloaded) != 1 || plan.Downloaded[0].Number != 4 {
		t.Errorf("not found %+v, downloaded %+v", plan.NotFound, plan.Downloaded)
	}

	job := plan.Job("test")
	if job.Title != "Dark Gathering: chapters 1-2 (2) from mango-mangapill name" || job.MangaID != "mp" || len(job.Providers) != 1 || job.Providers[0] != "mango-mangapill" || len(job.Chapters) != 2 {
		t.Errorf("job %+v", job)
	}
	got := job.Chapters[0]
	if got.Info().Title != "Lie Low" || got.Info().URL != "https://mangapill.com/1" || got.Volume().Info().Number != 2 || got.Volume().Manga().Info().ID != "md" {
		t.Errorf("chapter %+v of %+v", got.Info(), got.Volume().Manga().Info())
	}
	if w, ok := got.(mangadata.WrappedChapter); !ok || w.Unwrap().Volume().Manga().Info().ID != "mp" {
		t.Errorf("chapter %T doesn't unwrap to mangapill's", got)
	}

	// each named as asked, a number only too
	providers["mango-mangadex"].chapters[1] = ch(md, 2, "Ours", "", "retired")
	req.FromTitles = []float32{1}
	if plan, err = c.PlanFill(ctx, req); err != nil || len(plan.Found) != 2 || plan.Found[0].Title != "Chapter 1" || plan.Found[1].Title != "Ours" || plan.Found[1].OwnTitle != "Ours" {
		t.Errorf("their titles: %+v %v", plan.Found, err)
	}
	req.FromTitles = nil
	req.Chapters = "2-3"
	if plan, err = c.PlanFill(ctx, req); err != nil || len(plan.Found) != 1 || plan.Found[0].Number != 2 || len(plan.NotFound) != 1 {
		t.Errorf("2-3: %+v %v", plan, err)
	}
	// a version from the manga's own provider: a processed chapter's original again
	home, _, err := c.env.Storage.Library().MangaBySource("mango-mangadex", "md")
	if err != nil {
		t.Fatal(err)
	}
	download(t, c, "Dark Gathering", "mango-mangadex", "md", "Dark Gathering", 5)
	own, err := c.PlanVersionFetch(ctx, VersionFetchReq{Manga: home.ID, From: RetitleFrom{Provider: "mango-mangadex", MangaID: "md"}, Chapters: []string{"5"}})
	if err != nil || len(own.Found) != 1 || own.Found[0].Number != 5 || own.From.ID != "mango-mangadex" || own.Processing != nil || len(own.Blocked) != 0 {
		t.Errorf("its own provider: %+v %v", own, err)
	}
	req.From.Provider = "mango-mangadex"
	if _, err := c.PlanFill(ctx, req); !errors.Is(err, ErrInvalid) {
		t.Errorf("same provider: %v", err)
	}
}

type keptProvider struct {
	infoProvider
	asked *int
}

func (l keptProvider) MangaVolumes(context.Context, mangadata.Manga) ([]mangadata.Volume, error) {
	return []mangadata.Volume{fillVol{&fillManga{mangadata.MangaInfo{ID: "kept"}}}}, nil
}

func (l keptProvider) VolumeChapters(context.Context, mangadata.Volume) ([]mangadata.Chapter, error) {
	*l.asked++
	return nil, nil
}

type keptLoader struct {
	infoLoader
	asked *int
}

func (l keptLoader) Load(context.Context) (libmangal.Provider, error) {
	return keptProvider{infoProvider{info: l.info}, l.asked}, nil
}

// A cached plan takes the kept list and says when it was listed; else the site is asked.
func TestPlanKeptLists(t *testing.T) {
	testCore(t)
	asked := 0
	cl, err := libmangal.NewClientContext(t.Context(), keptLoader{infoLoader{libmangal.ProviderInfo{ID: "list-provider", Name: "l", Version: "1.0.0"}}, &asked}, libmangal.DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	manga := &fillManga{mangadata.MangaInfo{ID: "kept"}}
	for _, step := range []struct {
		cached bool
		fresh  []string
		asked  int
	}{{true, nil, 1}, {true, []string{"other"}, 1}, {true, []string{"list-provider"}, 2}, {false, nil, 3}} {
		ctx, l := withLists(t.Context(), step.cached, step.fresh)
		if _, err := listFor(ctx, cl, manga); err != nil {
			t.Fatal(err)
		}
		if asked != step.asked || len(l.got) != 1 || l.got[0].At.IsZero() || l.got[0].Provider != "list-provider" {
			t.Errorf("cached %t: asked %d times, want %d; listed %+v", step.cached, asked, step.asked, l.got)
		}
	}
}

// A number two volumes have is matched by its volume, any other by the number alone.
func TestChapterAt(t *testing.T) {
	ch := func(volume, number float32, url string) mangadata.Chapter {
		return client.Fill{Manga: &fillManga{}}.Chapter(fillCh{mangadata.ChapterInfo{Number: number, URL: url}, fillVol{&fillManga{}}}, "", mangadata.VolumeInfo{Number: volume})
	}
	volumes, plain := []mangadata.Chapter{ch(1, 1, "v1"), ch(2, 1, "v2")}, []mangadata.Chapter{ch(0, 1, "plain")}
	for _, step := range []struct {
		list   []mangadata.Chapter
		volume float32
		same   bool
		want   string
	}{{volumes, 2, true, "v2"}, {volumes, 2, false, "v2"}, {volumes, 0, false, "v1"}, {volumes, 3, true, ""}, {plain, 2, false, "plain"}, {plain, 2, true, ""}} {
		got := ""
		if ch := chapterAt(step.list, selector.Position{Volume: step.volume, Number: 1}, step.same); ch != nil {
			got = ch.Info().URL
		}
		if got != step.want {
			t.Errorf("volume %v, same volume %t: %q, want %q", step.volume, step.same, got, step.want)
		}
	}
}

// Two volumes with a chapter 1 each: both are planned, and picked by volume.
func TestPlanVersionFetchVolumes(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk")
	if err := os.MkdirAll(filepath.Join(root, "Berserk"), 0o755); err != nil {
		t.Fatal(err)
	}
	for v := range 2 {
		path := filepath.Join(root, "Berserk", fmt.Sprintf("v%d.cbz", v+1))
		if err := os.WriteFile(path, []byte("cbz"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := c.env.Storage.Library().RecordDownload(root, "Berserk", storage.Download{Path: path, Provider: "p", MangaID: "b", MangaTitle: "Berserk", Volume: float32(v + 1), Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	other := &fillManga{mangadata.MangaInfo{ID: "o", Title: "Berserk"}}
	var chapters []mangadata.Chapter
	for _, v := range []float32{1, 2} {
		chapters = append(chapters, client.Fill{Manga: other}.Chapter(fillCh{mangadata.ChapterInfo{Number: 1, URL: fmt.Sprintf("https://x/%v", v)}, fillVol{other}}, "", mangadata.VolumeInfo{Number: v}))
	}
	env := c.env
	env.ProviderChapters = func(ctx context.Context, provider, _, _, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		cl, err := libmangal.NewClientContext(ctx, infoLoader{libmangal.ProviderInfo{ID: provider, Name: provider, Version: "1.0.0"}}, libmangal.DefaultClientOptions())
		return cl, other, chapters, func() {}, err
	}
	c, _ = New(ctx, env)
	for _, step := range []struct {
		pick []string
		want []string
	}{{nil, []string{"https://x/1", "https://x/2"}}, {[]string{"v2:1"}, []string{"https://x/2"}}} {
		plan, err := c.PlanVersionFetch(ctx, VersionFetchReq{Manga: m.ID, Chapters: step.pick, From: RetitleFrom{Provider: "o"}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, ch := range plan.Found {
			got = append(got, ch.URL)
		}
		if !slices.Equal(got, step.want) || len(plan.downloads) != len(step.want) {
			t.Errorf("%v: %v, want %v", step.pick, got, step.want)
		}
	}
	if _, err := c.PlanVersionFetch(ctx, VersionFetchReq{Manga: m.ID, Chapters: []string{"v3:1"}, From: RetitleFrom{Provider: "o"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such volume: %v", err)
	}
}
