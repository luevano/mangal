package core

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// a version kept in .versions/ becomes the chapter (another format: another extension),
// the old one goes to .versions/, undo puts them back
func TestUseVersion(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	dir := filepath.Join(root, "Berserk")
	if err := os.MkdirAll(filepath.Join(dir, library.VersionsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, library.VersionsDir, "1-aa.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := c.env.Storage.Library().AddVersion(storage.Version{Download: dl.Path, File: "1-aa.zip", Kind: storage.VersionProvider, Provider: "q", Format: "ZIP", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}

	p, err := c.Changes.Plan(ctx, UseVersionReq{Manga: m.ID, Version: v.ID})
	if err != nil || p.Nothing || len(p.Blocked) != 0 {
		t.Fatalf("plan %q %q %v", p.Lines, p.Blocked, err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	zip := library.VersionTarget(dl.Path, "x.zip")
	if data, err := os.ReadFile(zip); err != nil || string(data) != "zip" {
		t.Fatalf("chapter %q %v", data, err)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 2 || list.Versions[0].ID != v.ID || list.Versions[0].Download != zip || list.Versions[1].Kind != storage.VersionOriginal || list.Versions[1].File == "" {
		t.Fatalf("versions %+v", list.Versions)
	}
	if data, err := os.ReadFile(filepath.Join(dir, library.VersionsDir, list.Versions[1].File)); err != nil || string(data) != "cbz" {
		t.Fatalf("original %q %v", data, err)
	}
	if got := downloadsOf(t, c, m.ID)[0]; got.Path != zip || got.Format != "ZIP" {
		t.Errorf("download %+v", got)
	}

	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(dl.Path); err != nil || string(data) != "cbz" {
		t.Fatalf("undone %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, library.VersionsDir, "1-aa.zip")); err != nil {
		t.Errorf("version not back: %v", err)
	}
}

func downloadsOf(t *testing.T, c *Core, manga int64) []storage.Download {
	t.Helper()
	dls, err := c.env.Storage.Library().Downloads(manga)
	if err != nil || len(dls) == 0 {
		t.Fatalf("downloads %v %v", dls, err)
	}
	return dls
}

// a chapter's info is read on the first request and kept, read again when the file changes
func TestChapterInfo(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	writeTestCBZ(t, dl.Path, encodePNG(t, testArt(1)), encodePNG(t, image.NewGray(image.Rect(0, 0, 200, 80))))
	d, err := c.Versions.Info(ctx, m.ID, "1")
	if err != nil {
		t.Fatal(err)
	}
	i := d.Info
	if i.Pages != 2 || i.ImageFormats["png"] != 2 || i.Spreads != 2 || i.MinWidth != 90 || i.MaxWidth != 200 || i.Size == 0 {
		t.Fatalf("info %+v", i)
	}
	if _, ok, _ := c.env.Storage.Library().ChapterInfo(dl.Path); !ok {
		t.Error("not kept")
	}
	// the file changed: read again
	writeTestCBZ(t, dl.Path, encodePNG(t, image.NewGray(image.Rect(0, 0, 50, 70))))
	if d, err := c.Versions.Info(ctx, m.ID, dl.Path); err != nil || d.Info.Pages != 1 || d.Info.Spreads != 0 {
		t.Fatalf("again %+v %v", d.Info, err)
	}
	if left, err := c.env.Storage.Library().WithoutChapterInfo(m.ID); err != nil || len(left) != 0 {
		t.Errorf("without info %v %v", left, err)
	}
}

func writeTestCBZ(t *testing.T, path string, pages ...[]byte) {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i, p := range pages {
		f, err := w.Create(fmt.Sprintf("%04d.png", i+1))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(p)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// another provider's chapter, downloaded to the staging folder, is kept as a version
func TestKeepFetched(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	staging := library.VersionStaging(root)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestCBZ(t, filepath.Join(staging, "1.cbz"), encodePNG(t, testArt(1)))
	plan := VersionFetchPlan{library: m, downloads: map[selector.Position]storage.Download{downloadPosition(dl): dl}}
	plan.From.ID = "other"
	plan.FromManga.ID, plan.FromManga.Title = "cm-colored", "Berserk (Official Colored)"
	plan.Found = []FillChapter{{Number: dl.Chapter, Title: dl.ChapterTitle, FromTitle: "matched at plan time"}}
	plan.fill = client.Fill{Manga: &fillManga{mangadata.MangaInfo{ID: "b", Title: "Berserk"}}, From: plan.From, Staging: staging}
	// the download is the provider's chapter under the library's title: its own is recorded
	src := fillCh{mangadata.ChapterInfo{Number: dl.Chapter, Title: "The Black Swordsman (colored)", URL: "https://x/1"}, fillVol{&fillManga{mangadata.MangaInfo{ID: "cm-colored"}}}}
	results := client.Results{{Chapter: plan.fill.Chapter(src, dl.ChapterTitle, mangadata.VolumeInfo{}), Down: &metadata.DownloadedChapter{Directory: staging, Filename: "1.cbz", Pages: 1}}}
	if n, err := c.keepFetched(ctx, plan, results); err != nil || n != 1 {
		t.Fatalf("kept %d %v", n, err)
	}
	list, err := c.Versions.List(ctx, m.ID)
	if err != nil || len(list.Versions) != 2 {
		t.Fatalf("versions %+v %v", list, err)
	}
	var got storage.Version
	for _, v := range list.Versions {
		if !v.Active {
			got = v
		} else if v.Kind != storage.VersionOriginal || v.Provider != "p" || v.MangaID != "b" || v.MangaTitle != dl.MangaTitle || v.ChapterTitle != dl.ChapterTitle || v.Chapter == nil {
			t.Errorf("active %+v", v)
		}
	}
	// where it came from: the other provider's manga and chapter
	if got.MangaID != "cm-colored" || got.MangaTitle != "Berserk (Official Colored)" || got.ChapterTitle != "The Black Swordsman (colored)" || got.Chapter == nil || *got.Chapter != dl.Chapter || got.ChapterURL != "https://x/1" {
		t.Errorf("origin %+v", got)
	}
	if got.Kind != storage.VersionProvider || got.Provider != "other" || got.Pages != 1 || got.Format != "CBZ" || got.Info == nil {
		t.Errorf("version %+v", got)
	}
	if _, err := os.Stat(filepath.Join(m.Path(), library.VersionsDir, got.File)); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Errorf("staging left: %v", err)
	}
}

// a repack is a new version: kept aside (inactive), or made active with the one it
// replaces trashed (originals not kept), undo putting it back
func TestRepackChapters(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	portrait := encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90)))
	writeTestCBZ(t, dl.Path, portrait, encodePNG(t, image.NewGray(image.Rect(0, 0, 200, 80))), portrait)
	original, _ := os.ReadFile(dl.Path)

	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1", Remove: []int{3}}}, Processing: Processing{Split: true}, Inactive: true}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil || len(p.Blocked) != 0 || len(p.Lines) != 3 {
		t.Fatalf("plan %q %q %v", p.Lines, p.Blocked, err)
	}
	if want := "chapter 1: removed 1 page, split 1 spread (right to left) (the chapter doesn't say its direction), 3 pages → 3, a new CBZ version"; p.Lines[0] != want {
		t.Errorf("line %q", p.Lines[0])
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dl.Path); !bytes.Equal(data, original) {
		t.Error("inactive repack changed the chapter")
	}
	list, _ := c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 2 || list.Versions[1].Kind != storage.VersionRepack || list.Versions[1].Active || list.Versions[1].Pages != 3 || !list.Versions[0].Active {
		t.Fatalf("versions %+v", list.Versions)
	}

	// made active, the original isn't kept: the trash has it
	req.Inactive, req.Chapters[0].Remove = false, nil
	if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	list, _ = c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 2 || !list.Versions[0].Active || list.Versions[0].Pages != 4 || list.Versions[1].Pages != 3 || list.Versions[1].Active {
		t.Fatalf("versions %+v", list.Versions)
	}
	if got := downloadsOf(t, c, m.ID)[0]; got.Path != dl.Path || got.Pages != 4 {
		t.Errorf("download %+v", got)
	}
	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dl.Path); !bytes.Equal(data, original) {
		t.Error("undo didn't bring the original back")
	}
	if list, _ = c.Versions.List(ctx, m.ID); len(list.Versions) != 2 || !list.Versions[0].Active || list.Versions[0].Kind != storage.VersionOriginal {
		t.Errorf("undone versions %+v", list.Versions)
	}
}

// a repack in another format (the version and the chapter become it) and at the fold;
// formats it can't write and made-up split modes are refused
func TestRepackFormat(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	portrait := encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90)))
	writeTestCBZ(t, dl.Path, portrait, encodePNG(t, image.NewGray(image.Rect(0, 0, 200, 80))))

	for _, p := range []Processing{{Format: "Images"}, {Format: "MOBI"}, {Split: true, SplitMode: "edge"}} {
		req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: p}
		if _, err := c.Changes.Plan(ctx, req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", p, err)
		}
	}
	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Split: true, SplitMode: SplitFold, Direction: DirectionLTR, Format: "zip"}}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil || len(p.Lines) == 0 {
		t.Fatalf("plan %q %v", p.Lines, err)
	}
	if want := "chapter 1: split 1 spread (left to right, at the fold), as ZIP, 2 pages → 3, a new ZIP version"; p.Lines[0] != want {
		t.Errorf("line %q", p.Lines[0])
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	got := downloadsOf(t, c, m.ID)[0]
	if !strings.HasSuffix(got.Path, ".zip") || got.Format != "ZIP" || got.Pages != 3 {
		t.Errorf("download %+v", got)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	if len(list.Versions) == 0 || !list.Versions[0].Active || list.Versions[0].Format != "ZIP" {
		t.Errorf("versions %+v", list.Versions)
	}
	if s := (Processing{Split: true, SplitMode: SplitFold, Format: "TARGZ"}).Steps(); strings.Join(s, ", ") != "split spreads at the fold, as TARGZ" {
		t.Errorf("steps %q", s)
	}
	if !(Processing{Format: "ZIP"}).Any() || (Processing{Format: "CBZ"}).Any() {
		t.Error("any")
	}
}

// a PDF version says it can't be read back, and isn't repacked again
func TestRepackPDF(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	writeTestCBZ(t, dl.Path, encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90))))

	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Format: "pdf"}}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	cp := p.Detail.(RepackDetail).Chapters[0]
	if !cp.NoPages || !cp.NoComicInfo || !strings.Contains(strings.Join(p.Lines, "\n"), "can't be read back") {
		t.Errorf("plan %+v %q", cp, p.Lines)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := downloadsOf(t, c, m.ID)[0]; got.Format != "PDF" {
		t.Errorf("download %+v", got)
	}
	// its info has no pages to read, and doesn't fail
	if d, err := c.Versions.Info(ctx, m.ID, "1"); err != nil || d.Info.Pages != 0 || len(d.Versions) == 0 || d.Versions[0].Pages != 1 {
		t.Errorf("info %+v %v", d, err)
	}
	req.Processing = Processing{Format: "CBZ", WebP: true}
	if p, err := c.Changes.Plan(ctx, req); err != nil || len(p.Blocked) == 0 {
		t.Errorf("repack of a PDF: %q %v", p.Blocked, err)
	}
}

// deleting a version is planned first (nothing moves), then trashes its file and forgets
// it; undo brings both back; the active one can't be deleted
func TestDeleteVersion(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	file := filepath.Join(root, "Berserk", library.VersionsDir, "1-aa.cbz")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.ensureActiveVersion(dl); err != nil {
		t.Fatal(err)
	}
	v, err := c.env.Storage.Library().AddVersion(storage.Version{Download: dl.Path, File: "1-aa.cbz", Kind: storage.VersionProvider, Provider: "q", Format: "CBZ", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	versions := func() []storage.Version {
		list, err := c.Versions.List(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return list.Versions
	}

	active := versions()[0]
	if p, err := c.Changes.Plan(ctx, DeleteVersionReq{Manga: m.ID, Version: active.ID}); err != nil || len(p.Blocked) == 0 {
		t.Errorf("deleting the active one: %q %v", p.Blocked, err)
	}
	p, err := c.Changes.Plan(ctx, DeleteVersionReq{Manga: m.ID, Version: v.ID})
	if err != nil || len(p.Blocked) != 0 || p.Nothing {
		t.Fatalf("plan %q %q %v", p.Lines, p.Blocked, err)
	}
	if d, ok := p.Detail.(VersionDetail); !ok || !d.Delete || d.Version.ID != v.ID || d.Active.ID != active.ID {
		t.Errorf("detail %+v", p.Detail)
	}
	if _, err := os.Stat(file); err != nil || len(versions()) != 2 {
		t.Fatalf("the plan changed something: %v", err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("version file still there: %v", err)
	}
	if list := versions(); len(list) != 1 || list[0].ID != active.ID {
		t.Errorf("versions %+v", list)
	}
	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "other" {
		t.Errorf("undone file %q %v", data, err)
	}
	if list := versions(); len(list) != 2 || list[1].ID != v.ID {
		t.Errorf("undone versions %+v", list)
	}
}

// a version that isn't the active one is repacked from its own file, the new version
// says it came from it; a repack of the chapter comes from the active one
func TestRepackFromVersion(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	portrait := encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90)))
	writeTestCBZ(t, dl.Path, portrait)
	other := filepath.Join(root, "Berserk", library.VersionsDir, "1-aa.cbz")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestCBZ(t, other, portrait, portrait, portrait)
	if err := c.ensureActiveVersion(dl); err != nil {
		t.Fatal(err)
	}
	v, err := c.env.Storage.Library().AddVersion(storage.Version{Download: dl.Path, File: "1-aa.cbz", Kind: storage.VersionProvider, Provider: "q", Format: "CBZ", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1", Remove: []int{3}, Version: v.ID}}, Inactive: true}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil || len(p.Blocked) != 0 {
		t.Fatalf("plan %q %q %v", p.Lines, p.Blocked, err)
	}
	if d := p.Detail.(RepackDetail); d.Chapters[0].Version != v.ID || d.Chapters[0].Pages != 3 || d.Chapters[0].PagesAfter != 2 {
		t.Errorf("chapter plan %+v", d.Chapters[0])
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	var repack storage.Version
	for _, x := range list.Versions {
		if x.Kind == storage.VersionRepack {
			repack = x
		}
	}
	if repack.Source != v.ID || repack.Pages != 2 {
		t.Errorf("repack %+v", repack)
	}

	// the chapter's own (the active one): its source is the original
	req.Chapters[0].Version, req.Chapters[0].Remove = 0, nil
	req.WebP = true
	if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	list, _ = c.Versions.List(ctx, m.ID)
	if list.Versions[0].Kind != storage.VersionOriginal || !list.Versions[0].Active {
		t.Fatalf("versions %+v", list.Versions)
	}
	if newest := list.Versions[1]; newest.Kind != storage.VersionRepack || newest.Source != list.Versions[0].ID {
		t.Errorf("repack of the chapter %+v", newest)
	}
}

// deleting the chapter in use: the most recently made version takes its place (or the
// one picked), the chapter stays; undo brings the file back in use; all_versions deletes
// them too; a whole manga's plan names its versions
func TestDeleteTakesOver(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	lib := c.env.Storage.Library()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1, 2)
	dls := downloadsOf(t, c, m.ID)
	dir := filepath.Join(root, "Berserk", library.VersionsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	version := func(dl storage.Download, file, kind string, created int64) storage.Version {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644); err != nil {
			t.Fatal(err)
		}
		v, err := lib.AddVersion(storage.Version{Download: dl.Path, File: file, Kind: kind, Provider: "q", Format: strings.ToUpper(strings.TrimPrefix(filepath.Ext(file), ".")), Created: time.Unix(created, 0)})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	old := version(dls[0], "1-aa.zip", storage.VersionProvider, 10)
	newer := version(dls[0], "1-bb.cbz", storage.VersionRepack, 20)
	two := version(dls[1], "2-cc.cbz", storage.VersionRepack, 30)
	apply := func(p Plan) {
		t.Helper()
		if len(p.Blocked) != 0 {
			t.Fatalf("blocked %q", p.Blocked)
		}
		if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
			t.Fatal(err)
		}
	}
	undo := func() {
		t.Helper()
		up, err := c.Changes.Plan(ctx, UndoReq{})
		if err != nil {
			t.Fatal(err)
		}
		apply(up)
	}
	read := func(path string) string {
		data, _ := os.ReadFile(path)
		return string(data)
	}

	// the default: the newest
	p, err := c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "1"})
	if err != nil {
		t.Fatal(err)
	}
	d := p.Detail.(DeletePlan)
	if d.TakesOver == nil || d.TakesOver.ID != newer.ID || d.Picked || len(d.Versions) != 2 || !strings.Contains(strings.Join(p.Lines, "\n"), "the most recently made") {
		t.Fatalf("plan %q %+v", p.Lines, d)
	}
	apply(p)
	if got := read(dls[0].Path); got != "1-bb.cbz" {
		t.Fatalf("chapter %q", got)
	}
	list, _ := lib.DownloadVersions(dls[0].Path)
	if len(list) != 2 || !list[slices.IndexFunc(list, func(v storage.Version) bool { return v.ID == newer.ID })].Active {
		t.Fatalf("versions %+v", list)
	}
	undo()
	if got := read(dls[0].Path); got != "cbz" {
		t.Fatalf("undone chapter %q", got)
	}
	if read(filepath.Join(dir, "1-bb.cbz")) != "1-bb.cbz" {
		t.Fatal("the version isn't back")
	}
	if list, _ := lib.DownloadVersions(dls[0].Path); len(list) != 2 || list[0].Active || list[1].Active {
		t.Fatalf("undone versions %+v", list)
	}

	// picked: another format, another extension
	p, err = c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "1", Version: old.ID})
	if err != nil || !p.Detail.(DeletePlan).Picked {
		t.Fatalf("picked %v %+v", err, p.Detail)
	}
	apply(p)
	zip := library.VersionTarget(dls[0].Path, "x.zip")
	if read(zip) != "1-aa.zip" {
		t.Fatalf("picked chapter %q", read(zip))
	}
	if _, err := os.Stat(dls[0].Path); !os.IsNotExist(err) {
		t.Fatalf("the cbz is still there: %v", err)
	}
	// deleting it again (a version with a row now): the other takes over
	if p, err = c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "1"}); err != nil {
		t.Fatal(err)
	}
	apply(p)
	if read(dls[0].Path) != "1-bb.cbz" {
		t.Fatalf("second delete %q", read(dls[0].Path))
	}
	if list, _ := lib.DownloadVersions(dls[0].Path); len(list) != 1 || list[0].ID != newer.ID {
		t.Fatalf("after the second delete %+v", list)
	}

	if _, err := c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "2", Version: two.ID, AllVersions: true}); !errors.Is(err, ErrInvalid) {
		t.Errorf("both %v", err)
	}
	if _, err := c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "2", Version: old.ID}); !errors.Is(err, ErrNotFound) {
		t.Errorf("another chapter's version %v", err)
	}

	// the whole manga names its versions
	if p, err = c.Changes.Plan(ctx, DeleteReq{Manga: m.ID}); err != nil || len(p.Detail.(DeletePlan).Versions) != 1 || !strings.Contains(strings.Join(p.Lines, "\n"), "1 other version") {
		t.Fatalf("manga %q %v", p.Lines, err)
	}

	// all versions: the chapter and its versions go
	if p, err = c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "2", AllVersions: true}); err != nil || p.Detail.(DeletePlan).TakesOver != nil {
		t.Fatalf("all %v %+v", err, p.Detail)
	}
	apply(p)
	if _, err := os.Stat(filepath.Join(dir, "2-cc.cbz")); !os.IsNotExist(err) {
		t.Fatalf("version 2 still there: %v", err)
	}
	if dls := downloadsOf(t, c, m.ID); len(dls) != 1 {
		t.Fatalf("downloads %+v", dls)
	}
}

// every version says what its pages are: from its info, else from its file's names
func TestVersionsPageFormat(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	dir := filepath.Join(root, "Berserk", library.VersionsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"1.webp", "2.webp", "ComicInfo.xml"} {
		if _, err := zw.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1-aa.cbz"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := c.env.Storage.Library()
	byNames, err := lib.AddVersion(storage.Version{Download: dl.Path, File: "1-aa.cbz", Kind: storage.VersionProvider, Provider: "q", Format: "CBZ", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	byInfo, err := lib.AddVersion(storage.Version{Download: dl.Path, File: "1-bb.cbz", Kind: storage.VersionRepack, Format: "CBZ", Created: time.Now(),
		Info: &storage.ChapterInfo{Pages: 2, ImageFormats: map[string]int{"png": 1, "jpeg": 1}}})
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.Versions.List(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list.Versions {
		want := map[int64]string{byNames.ID: "webp", byInfo.ID: "mixed"}[v.ID]
		if v.PageFormat != want {
			t.Errorf("version %d (%s): page format %q, want %q", v.ID, v.Kind, v.PageFormat, want)
		}
	}
}

// a manga's size with its versions: the recorded sizes, else the file's
func TestSizeWithVersions(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	if err := os.MkdirAll(filepath.Join(root, "Berserk", library.VersionsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Berserk", library.VersionsDir, "1-aa.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := c.env.Storage.Library()
	for _, v := range []storage.Version{
		{Download: dl.Path, Kind: storage.VersionOriginal, Format: "CBZ", Size: 1000, Created: time.Now(), Active: true},
		{Download: dl.Path, File: "1-aa.zip", Kind: storage.VersionProvider, Format: "ZIP", Created: time.Now()},
		{Download: dl.Path, File: "1-bb.cbz", Kind: storage.VersionRepack, Format: "CBZ", Size: 40, Created: time.Now()},
	} {
		if _, err := lib.AddVersion(v); err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.Library.Manga(ctx, m.ID)
	if err != nil || got.SizeWithVersions != got.Size+43 {
		t.Fatalf("manga size %d with versions %d, %v", got.Size, got.SizeWithVersions, err)
	}
	list, err := c.Library.Mangas(ctx, MangasOptions{})
	if err != nil || list.Mangas[0].SizeWithVersions != got.SizeWithVersions {
		t.Fatalf("mangas %+v, %v", list.Mangas, err)
	}
	vl, _ := c.Versions.List(ctx, m.ID)
	if i := slices.IndexFunc(vl.Versions, func(v storage.Version) bool { return v.File == "1-aa.zip" }); i < 0 || vl.Versions[i].Size != 3 {
		t.Errorf("versions %+v", vl.Versions)
	}
}
