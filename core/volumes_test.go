package core

import (
	"context"
	"fmt"
	"github.com/luevano/mangal/v5/config"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/spf13/afero"
)

// a site whose chapter numbers restart each volume
type (
	vVolume struct {
		n     float32
		manga *fillManga
	}
	vChapter struct {
		info mangadata.ChapterInfo
		vol  vVolume
	}
	vPage     struct{}
	vProvider struct {
		libmangal.Provider
		info libmangal.ProviderInfo
	}
	vLoader struct{ info libmangal.ProviderInfo }
)

func (v vVolume) String() string                 { return fmt.Sprint(v.n) }
func (v vVolume) Info() mangadata.VolumeInfo     { return mangadata.VolumeInfo{Number: v.n} }
func (v vVolume) Manga() mangadata.Manga         { return v.manga }
func (c *vChapter) String() string               { return c.info.Title }
func (c *vChapter) Info() mangadata.ChapterInfo  { return c.info }
func (c *vChapter) Volume() mangadata.Volume     { return c.vol }
func (vPage) String() string                     { return "page" }
func (vPage) Extension() string                  { return ".jpg" }
func (vPage) Chapter() mangadata.Chapter         { return nil }
func (l vLoader) String() string                 { return l.info.ID }
func (l vLoader) Info() libmangal.ProviderInfo   { return l.info }
func (p vProvider) Info() libmangal.ProviderInfo { return p.info }
func (vProvider) SetLogger(*logger.Logger)       {}
func (vProvider) Close() error                   { return nil }
func (l vLoader) Load(context.Context) (libmangal.Provider, error) {
	return vProvider{info: l.info}, nil
}
func (vProvider) ChapterPages(_ context.Context, c mangadata.Chapter) ([]mangadata.Page, error) {
	if _, ok := c.(*vChapter); !ok {
		return nil, fmt.Errorf("not my chapter: %T", c)
	}
	return []mangadata.Page{vPage{}}, nil
}
func (p vProvider) GetPageImage(context.Context, mangadata.Page) ([]byte, error) {
	return []byte("image of " + p.info.ID), nil
}

// vList are the chapters "volume:number" of the manga, "-" after one unavailable; every
// title of a number is the same, so two volumes' files would get one name.
func vList(manga *fillManga, title string, positions ...string) []mangadata.Chapter {
	var out []mangadata.Chapter
	for _, p := range positions {
		var v, n float32
		if _, err := fmt.Sscanf(p, "%g:%g", &v, &n); err != nil {
			panic(err)
		}
		info := mangadata.ChapterInfo{Number: n, Title: fmt.Sprintf(title, n, v), URL: "https://x/" + manga.info.ID + "/" + strings.TrimSuffix(p, "-")}
		if strings.HasSuffix(p, "-") {
			info.Unavailable = "retired"
		}
		out = append(out, &vChapter{info, vVolume{v, manga}})
	}
	return out
}

// watchSource is a watch's provider over a client.
type watchSource struct {
	watch.Source
	c        *libmangal.Client
	manga    mangadata.Manga
	chapters []mangadata.Chapter
	got      *int
}

func (s watchSource) Info() libmangal.ProviderInfo { return s.c.Info() }
func (s watchSource) MangaByID(context.Context, string) (mangadata.Manga, bool, error) {
	return s.manga, true, nil
}
func (s watchSource) Chapters(context.Context, mangadata.Manga) ([]mangadata.Chapter, error) {
	return s.chapters, nil
}
func (s watchSource) Download(_ context.Context, chapters []mangadata.Chapter, _ func(client.Event)) client.Results {
	*s.got += len(chapters)
	return client.NewResults(chapters)
}

// the chapters of a library manga as "volume:number file (title)"
func volumeFiles(t *testing.T, lib storage.Library, manga int64) []string {
	t.Helper()
	downloads, err := lib.Downloads(manga)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range downloads {
		if !exists(d.Path) {
			t.Errorf("%s is gone", d.Path)
		}
		out = append(out, fmt.Sprintf("%g:%g %s", d.Volume, d.Chapter, filepath.Base(d.Path)))
	}
	slices.Sort(out)
	return out
}

func chapterCount(t *testing.T, lib storage.Library, manga int64) int {
	t.Helper()
	m, ok, err := lib.MangaByID(manga)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return m.Chapters
}

// MANGA-136 end to end: a number in two volumes downloads as two chapters with the switch,
// from the manga's provider and from another, and stays two
func TestVolumeRestarts(t *testing.T) {
	ctx := context.Background()
	st, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	lib := st.Library()
	c, root := testCore(t)
	c.env.Storage = st
	// the services keep their own env
	core, err := New(ctx, c.env)
	if err != nil {
		t.Fatal(err)
	}
	c = core

	loader := vLoader{libmangal.ProviderInfo{ID: "mango-vols", Name: "Vols", Version: "1.0.0"}}
	other := vLoader{libmangal.ProviderInfo{ID: "mango-gone", Name: "Gone", Version: "1.0.0"}}
	options := libmangal.DefaultClientOptions()
	options.ChapterIndex, options.MangaDirIndex = lib, lib
	clients := map[string]*libmangal.Client{}
	for _, l := range []vLoader{loader, other} {
		if clients[l.info.ID], err = libmangal.NewClientContext(ctx, l, options); err != nil {
			t.Fatal(err)
		}
	}
	manga := &fillManga{mangadata.MangaInfo{ID: "v", Title: "Restarts"}}
	filled := &fillManga{mangadata.MangaInfo{ID: "f", Title: "Filled"}}
	lists := map[string][]mangadata.Chapter{
		"v":      vList(manga, "Chapter %[1]g", "1:1", "1:2", "2:1", "2:2"),
		"f":      vList(filled, "Chapter %[1]g", "1:1-", "2:1-"),
		"f-from": vList(filled, "Chapter %[1]g", "1:1", "2:1"),
	}
	find := func(_ context.Context, provider, id, _, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		m := manga
		if strings.HasPrefix(id, "f") {
			m = filled
		}
		if id == "f" && provider == loader.info.ID {
			id = "f-from"
		}
		return clients[provider], m, lists[id], func() {}, nil
	}
	c.env.ProviderChapters = find
	c.env.AllChapters = func(context.Context, string, string, string, string) (libmangal.ProviderInfo, mangadata.Manga, []mangadata.Chapter, error) {
		return loader.info, manga, vList(manga, "Title %g of volume %g", "1:1", "1:2", "2:1", "2:2"), nil
	}

	dl := libmangal.DefaultDownloadOptions()
	dl.Directory, dl.Strict, dl.SearchMetadata, dl.DownloadMangaCover, dl.DownloadMangaBanner, dl.WriteSeriesJSON = root, false, false, false, false, false
	jobs := NewJobs(nil, JobsOptions{Find: find}).(localJobs)
	get := func(byVolume, skip bool, chapters ...mangadata.Chapter) {
		t.Helper()
		var refs []ChapterRef
		for _, ch := range chapters {
			refs = append(refs, ChapterRefOf(ch))
		}
		spec, err := jobs.downloadSpec(ctx, DownloadReq{Provider: loader.info.ID, MangaID: "v", ChapterRefs: refs, ByVolume: &byVolume, SearchMetadata: new(bool)})
		if err != nil {
			t.Fatal(err)
		}
		o := dl
		o.SkipIfExists = skip
		for _, r := range client.Download(ctx, clients[loader.info.ID], spec.Chapters, o, nil) {
			if r.Err != nil || r.Down == nil {
				t.Fatalf("download %v: %v", r.Chapter, r.Err)
			}
		}
	}
	list := lists["v"]
	extras := func() (out []mangadata.Chapter) {
		t.Helper()
		m, found, err := lib.MangaBySource(loader.info.ID, "v")
		if err != nil {
			t.Fatal(err)
		}
		var files ChapterFiles
		if found {
			if files.Downloads, err = lib.Downloads(m.ID); err != nil {
				t.Fatal(err)
			}
		}
		for i, s := range ProviderChapterStates(list, files) {
			if s.VolumeExtra {
				out = append(out, list[i])
			}
		}
		return out
	}

	// without the switch, as ever: one chapter of each number, the other volume's skipped
	get(false, true, list[0], list[1])
	get(false, true, list[2])
	m, ok, err := lib.MangaBySource(loader.info.ID, "v")
	if err != nil || !ok || chapterCount(t, lib, m.ID) != 2 {
		t.Fatalf("switch off: %+v %t %v", m, ok, err)
	}
	if got := extras(); !slices.Equal(got, []mangadata.Chapter{list[2], list[3]}) {
		t.Fatalf("extras %v", got)
	}
	// with it, the others are chapters of their own, their files told apart by the volume
	get(true, true, list[2], list[3])
	want := []string{
		"1:1 [0001.0] Chapter 1.cbz", "1:2 [0002.0] Chapter 2.cbz",
		"2:1 [0001.0] Chapter 1 (Vol. 2).cbz", "2:2 [0002.0] Chapter 2 (Vol. 2).cbz",
	}
	check := func(what string, lib storage.Library, id int64, want []string) {
		t.Helper()
		if got := volumeFiles(t, lib, id); !slices.Equal(got, want) || chapterCount(t, lib, id) != len(want) {
			t.Fatalf("%s: %d chapters %q, want %q", what, chapterCount(t, lib, id), got, want)
		}
	}
	check("switch on", lib, m.ID, want)
	if got := extras(); len(got) != 0 {
		t.Fatalf("extras left %v", got)
	}
	// a re-download without the switch goes over its own file, not the other volume's
	first := filepath.Join(m.Path(), "[0001.0] Chapter 1.cbz")
	before, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	get(false, false, list[2])
	if after, _ := os.ReadFile(first); !slices.Equal(before, after) {
		t.Error("volume 1's file was written over")
	}
	check("re-download", lib, m.ID, want)

	// a scan after losing the database keeps them two, by the names
	data, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	lost := storage.Library{DB: data}
	if _, err := (library.Scanner{Library: lost, FS: afero.NewOsFs()}).Scan(root, false); err != nil {
		t.Fatal(err)
	}
	mangas, err := lost.Mangas()
	if err != nil || len(mangas) != 1 || mangas[0].Chapters != 4 {
		t.Fatalf("scan of a lost database: %+v %v", mangas, err)
	}
	if _, err := c.Library.ScanManga(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	check("scan", lib, m.ID, want)

	// renamed: the same name for two gets the volume
	c.env.ChapterName = func(in libmangal.NameInput) string { return fmt.Sprintf("Ch %g", in.Chapter.Number) }
	if _, err := c.Changes.Apply(ctx, RenameReq{Chapters: true, Cached: true}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	want = []string{"1:1 Ch 1.cbz", "1:2 Ch 2.cbz", "2:1 Ch 1 (Vol. 2).cbz", "2:2 Ch 2 (Vol. 2).cbz"}
	check("rename", lib, m.ID, want)

	// retitled: each volume with its own title
	if _, err := c.Changes.Apply(ctx, RetitleReq{Manga: m.ID}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range downloads {
		if title := fmt.Sprintf("Title %g of volume %g", d.Chapter, d.Volume); d.ChapterTitle != title {
			t.Errorf("retitle: %s is titled %q, want %q", d.Path, d.ChapterTitle, title)
		}
	}
	check("retitle", lib, m.ID, want)

	// a watch check gets nothing and leaves them
	if _, err := st.Watches().Add(storage.Watch{Provider: loader.info.ID, MangaID: "v", Title: "Restarts", LibraryManga: m.ID, Enabled: true, Gaps: true}); err != nil {
		t.Fatal(err)
	}
	got := 0
	service := &watch.Service{Watches: st.Watches(), Library: lib, Options: watch.Options{ParallelProviders: 1, Notify: watch.NotifyNone, LockStale: time.Minute}, Now: time.Now,
		Source: func(context.Context, string) (watch.Source, error) {
			return watchSource{c: clients[loader.info.ID], manga: manga, chapters: list, got: &got}, nil
		}}
	report, err := service.Check(ctx, nil, watch.CheckOptions{})
	if err != nil || len(report.Results) != 1 || report.Results[0].Error != "" || got != 0 {
		t.Fatalf("watch check: %d downloaded, %+v %v", got, report.Results, err)
	}
	check("watch check", lib, m.ID, want)
	// a new volume's restarted chapters are new, though the library has their numbers
	seen := list
	list = append(slices.Clone(list), vList(manga, "Chapter %g", "3:1", "3:2")...)
	if report, err = service.Check(ctx, nil, watch.CheckOptions{DryRun: true}); err != nil || len(report.Results[0].Chapters) != 2 || report.Results[0].Chapters[0].Volume != 3 {
		t.Fatalf("watch check of a new volume: %+v %v", report.Results, err)
	}
	list = seen

	// merged into a manga with another chapter, then back apart by the undo
	keep := addManga(t, c, "Other", "mango-other", "o", "Other", 3)
	if _, err := c.Changes.Apply(ctx, MergeReq{Keep: keep.ID, Other: m.ID}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if n := chapterCount(t, lib, keep.ID); n != 5 || len(volumeFiles(t, lib, keep.ID)) != 5 {
		t.Fatalf("merge: %d chapters %q", n, volumeFiles(t, lib, keep.ID))
	}
	undoLast(t, c)
	check("undo of the merge", lib, m.ID, want)

	// from another provider: the manga's own has neither volume's chapter 1
	req := FillReq{Provider: other.info.ID, MangaID: "f", From: RetitleFrom{Provider: loader.info.ID, MangaID: "f"}, ByVolume: new(false)}
	plan, err := c.PlanFill(ctx, req)
	if err != nil || len(plan.Found) != 1 || len(plan.Extra) != 1 || plan.Extra[0].Volume != 2 {
		t.Fatalf("fill without the switch: %+v %v", plan, err)
	}
	req.ByVolume = new(true)
	if plan, err = c.PlanFill(ctx, req); err != nil || len(plan.Found) != 2 {
		t.Fatalf("fill with the switch: %+v %v", plan, err)
	}
	for _, r := range client.DownloadFill(ctx, clients[loader.info.ID], plan.fill, plan.chapters, dl, nil) {
		if r.Err != nil || r.Down == nil {
			t.Fatalf("fill %v: %v", r.Chapter, r.Err)
		}
	}
	fm, ok, err := lib.MangaBySource(other.info.ID, "f")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	check("fill", lib, fm.ID, []string{"1:1 [0001.0] Chapter 1.cbz", "2:1 [0001.0] Chapter 1 (Vol. 2).cbz"})
	if plan, err = c.PlanFill(ctx, req); err != nil || !plan.Nothing() || len(plan.Extra) != 0 {
		t.Fatalf("fill again: %+v %v", plan, err)
	}
}

// the picked language first, the most complete edition for the volumes it lacks
func TestPickCovers(t *testing.T) {
	list := []libmangal.MangaCover{
		{Volume: "1", Locale: "en", URL: "en1"}, {Volume: "2", Locale: "en", URL: "en2"},
		{Volume: "1", Locale: "ja", URL: "ja1"}, {Volume: "", Locale: "ja", URL: "none"},
	}
	need := func(n float32) bool { return n > 0 }
	for locale, want := range map[string]string{"": "en1 en2", "ja": "ja1 en2", "fr": "en1 en2"} {
		got := pickCovers(list, locale, need)
		if s := got[1].URL + " " + got[2].URL; s != want || len(got) != 2 {
			t.Errorf("%q: %s, want %s", locale, s, want)
		}
	}
}

func TestSetLayoutKeepsLookup(t *testing.T) {
	c, _ := testCore(t)
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	from := VolumeFrom{Provider: "q", ID: "x", Locale: "ja"}
	if err := c.setLayout(m.ID, &Layout{Kind: config.LayoutFlat, From: from}); err != nil {
		t.Fatal(err)
	}
	for _, l := range []*Layout{{Kind: config.LayoutFolders}, nil} {
		if err := c.setLayout(m.ID, l); err != nil {
			t.Fatal(err)
		}
		if own, err := c.layoutOf(m.ID); err != nil || own == nil || own.From != from {
			t.Fatalf("after %+v: %+v %v", l, own, err)
		}
	}
}
