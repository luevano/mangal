package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

// the series fields from the primary link's metadata, the rest of the file as it was; a
// zip without a ComicInfo.xml and a PDF only noted; series.json and the cover replaced;
// undo puts back the originals
func TestRewriteMetadata(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	env := c.env
	env.Metadata = func(_ context.Context, ids []metadata.ID) (metadata.Metadata, error) {
		if len(ids) == 1 && ids[0].Raw == "30002" {
			meta := testMeta("Berserk", "30002", "").(*mangadata.Metadata)
			meta.CoverImage = "https://img/b.jpg"
			return meta, nil
		}
		return nil, nil
	}
	env.Cover = func(context.Context, string) ([]byte, error) { return []byte("new cover"), nil }
	c, _ = New(ctx, env)
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1, 2)
	dir := filepath.Join(root, "Berserk")
	ch1, ch2 := filepath.Join(dir, "[0001.0] Chapter 1.cbz"), filepath.Join(dir, "[0002.0] Chapter 2.cbz")
	old := strings.Replace(testComicInfo, "<Series>Dark Gathering</Series>", "<Series>Dark Gathering</Series>\n  <Publisher>Shueisha</Publisher>", 1)
	writeCBZ(t, ch1, old)
	writeCBZ(t, ch2, "")
	pdf := filepath.Join(dir, "3.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.env.Storage.Library().RecordDownload(root, "Berserk", storage.Download{Path: pdf, Provider: "p", MangaID: "b", MangaTitle: "Berserk",
		Chapter: 3, Format: "PDF", Downloaded: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	cover, series := filepath.Join(dir, metadata.FilenameCoverJPG), filepath.Join(dir, metadata.FilenameSeriesJSON)
	for _, f := range []string{cover, series} {
		if err := os.WriteFile(f, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// no link yet
	req := RewriteMetadataReq{Mangas: []int64{m.ID}}
	if p, err := c.Changes.Plan(ctx, req); err != nil || !p.Nothing || p.Lines[0] != `1 Berserk: no metadata link` {
		t.Fatalf("no link: %q %v", p.Lines, err)
	}
	if err := c.env.Storage.Bindings().Set(storage.Binding{Provider: "p", MangaID: "b", Source: metadata.IDCodeAnilist, ID: "30002"}); err != nil {
		t.Fatal(err)
	}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Join(p.Lines, "\n")
	for _, want := range []string{
		`1 Berserk: from AniList 30002 "Berserk"`,
		`  Series: "Dark Gathering" -> "Berserk" (1 files)`,
		`  Writer: none -> "Miura" (1 files)`,
		`  Publisher: "Shueisha" -> none (1 files)`,
		`  rewrite the ComicInfo.xml of 1 chapters (0 unchanged)`,
		`  write series.json, cover.jpg`,
		`  skipped [0002.0] Chapter 2.cbz (CBZ): no ComicInfo.xml`,
		`  skipped 3.pdf (PDF): no ComicInfo.xml`,
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("plan lacks %q:\n%s", want, lines)
		}
	}
	res, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Detail != 3 || len(res.Lines) != 3 {
		t.Fatalf("result %+v", res)
	}
	_, files := readZip(t, ch1)
	ci := files["ComicInfo.xml"]
	for _, want := range []string{"<Title>Chapter 1</Title>", "<Series>Berserk</Series>", "<Writer>Miura</Writer>", `<Unknown attr="x">another tool's</Unknown>`, "<Notes>kept &amp; as is</Notes>"} {
		if !strings.Contains(ci, want) {
			t.Errorf("ComicInfo.xml lacks %s:\n%s", want, ci)
		}
	}
	if strings.Contains(ci, "Shueisha") || files["0001.jpg"] != "page one" {
		t.Errorf("ComicInfo.xml:\n%s", ci)
	}
	if data, _ := os.ReadFile(cover); string(data) != "new cover" {
		t.Errorf("cover %q", data)
	}
	if data, _ := os.ReadFile(series); !strings.Contains(string(data), "Berserk") {
		t.Errorf("series.json %s", data)
	}
	if dls, _ := c.env.Storage.Library().Downloads(m.ID); dls[0].Hash == "" {
		t.Errorf("no hash %+v", dls[0])
	}
	if p, err := c.Changes.Plan(ctx, req); err != nil || !p.Nothing {
		t.Errorf("again: %q %v", p.Lines, err)
	}

	undoLast(t, c)
	if _, files := readZip(t, ch1); files["ComicInfo.xml"] != old {
		t.Errorf("not undone:\n%s", files["ComicInfo.xml"])
	}
	for _, f := range []string{cover, series} {
		if data, _ := os.ReadFile(f); string(data) != "old" {
			t.Errorf("%s not undone: %q", f, data)
		}
	}
}
