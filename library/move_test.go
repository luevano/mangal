package library

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func newMover(t *testing.T, root string) Mover {
	t.Helper()
	return Mover{
		FS: afero.NewOsFs(), Library: newLibrary(t), Root: root, Modes: DefaultModes,
		ProviderDirs: true,
		ProviderName: func(p libmangal.ProviderInfo) string { return p.Name },
		MangaName: func(in libmangal.NameInput) string {
			if in.Metadata != nil {
				return in.Metadata.Title()
			}
			return in.Manga.Title
		},
	}
}

func TestMove(t *testing.T) {
	root := t.TempDir()
	m := newMover(t, root)
	lib := m.Library
	ctx := context.Background()
	asura := filepath.Join(root, "Asura")
	touch(t, filepath.Join(asura, "Berserk", "[0001.0] One.cbz"))
	writeMarker(t, filepath.Join(asura, "Berserk"), libmangal.MangaDirInfo{Provider: "asura", Manga: mangadata.MangaInfo{ID: "berserk", Title: "Berserk"},
		MetadataIDs: []metadata.ID{{Raw: "30002", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}})
	record(t, lib, asura, "Berserk", "[0001.0] One.cbz", 1, "asura")
	manga, _, _ := lib.MangaBySource("asura", "berserk")
	watches, bindings := storage.Watches(lib), storage.Bindings(lib)
	w, _ := watches.Add(storage.Watch{Provider: "asura", MangaID: "berserk", Title: "Berserk", LibraryManga: manga.ID})
	_ = bindings.Set(storage.Binding{Provider: "asura", MangaID: "berserk", Source: "al", ID: "30002"})

	pill := libmangal.ProviderInfo{ID: "pill", Name: "Mangapill"}
	to := &dirManga{info: mangadata.MangaInfo{ID: "1/berserk", Title: "Berserk (Pill)", URL: "https://mangapill.com/manga/1/berserk"}}
	// the default adopts the new title and the folder name the template gives (Full too)
	for _, opts := range []MoveOptions{{}, {Full: true}} {
		full, err := m.PlanMove(ctx, manga, pill, to, opts)
		if err != nil {
			t.Fatal(err)
		}
		if full.Title != "Berserk (Pill)" || full.Manga.Title != "Berserk" || full.Dir != filepath.Join(root, "Mangapill", "Berserk (Pill)") || !full.Full {
			t.Errorf("full plan %+v", full)
		}
		if o := full.Outcome; o == nil || o.Dir != full.Dir || o.Title != full.Title || o.ProviderDir != "Mangapill" ||
			!slices.Equal(reasonCodes(*o), []string{ReasonProviderDir, ReasonProviderName, ReasonNameFallback}) {
			t.Errorf("outcome %+v", full.Outcome)
		}
	}

	// source only keeps the title and the folder's name
	plan, err := m.PlanMove(ctx, manga, pill, to, MoveOptions{SourceOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	newDir := filepath.Join(root, "Mangapill", "Berserk")
	if plan.Dir != newDir || plan.Watch == nil || plan.Watch.ID != w.ID || len(plan.Bindings) != 1 || plan.Old == nil {
		t.Fatalf("plan %+v", plan)
	}
	// a source added, the old one kept; the folder, its marker, the watch and the binding follow
	if plan.HasSource || plan.Provider.ID != "pill" || plan.To.ID != "1/berserk" || plan.From != filepath.Join(asura, "Berserk") {
		t.Errorf("source %+v", plan)
	}
	if plan.Old.Provider != "asura" || plan.Old.Manga.ID != "berserk" || plan.Marker.Provider != "pill" || plan.Marker.Manga.ID != "1/berserk" {
		t.Errorf("marker %+v -> %+v", plan.Old, plan.Marker)
	}
	if b := plan.Bindings[0]; b.Source != "al" || b.ID != "30002" {
		t.Errorf("binding %+v", b)
	}
	if err := m.ApplyMove(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "[0001.0] One.cbz")); err != nil {
		t.Error(err)
	}
	info, err := libmangal.ReadMangaDirInfo(m.FS, newDir)
	if err != nil || info.Provider != "pill" || info.Manga.ID != "1/berserk" || len(info.MetadataIDs) != 1 {
		t.Errorf("marker %+v, %v", info, err)
	}
	got, _, _ := lib.MangaByID(manga.ID)
	if got.Path() != newDir || len(got.Sources) != 2 || got.Title != "Berserk" ||
		!slices.ContainsFunc(got.Sources, func(s storage.Source) bool { return s.Provider == "pill" && s.URL == to.info.URL }) {
		t.Errorf("manga %+v", got)
	}
	if ok, _ := lib.HasDownload(filepath.Join(newDir, "[0001.0] One.cbz")); !ok {
		t.Error("download path not updated")
	}
	if gotW, _ := watches.Get(w.ID); gotW.Provider != "pill" || gotW.MangaID != "1/berserk" {
		t.Errorf("watch %+v", gotW)
	}
	if list, _ := bindings.Get("pill", "1/berserk"); len(list) != 1 || list[0].ID != "30002" {
		t.Errorf("bindings %+v", list)
	}

	// another library manga has the new provider's manga: merge them instead
	touch(t, filepath.Join(asura, "Vagabond", "1.cbz"))
	if err := lib.RecordDownload(asura, "Vagabond", storage.Download{Path: filepath.Join(asura, "Vagabond", "1.cbz"), Provider: "asura", MangaID: "vagabond", MangaTitle: "Vagabond", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	vagabond, _, _ := lib.MangaBySource("asura", "vagabond")
	if _, err := m.PlanMove(ctx, vagabond, pill, to, MoveOptions{}); err == nil || !strings.Contains(err.Error(), "merge 2 into it") {
		t.Errorf("onto another manga: %v", err)
	}
}

// TestMoveUndo: when the library can't change, the folder and its .libmangal.json go back.
func TestMoveUndo(t *testing.T) {
	root := t.TempDir()
	m := newMover(t, root)
	dir := filepath.Join(root, "Asura", "Berserk")
	touch(t, filepath.Join(dir, "1.cbz"))
	old := libmangal.MangaDirInfo{Provider: "asura", Manga: mangadata.MangaInfo{ID: "berserk", Title: "Berserk"}}
	writeMarker(t, dir, old)
	record(t, m.Library, filepath.Dir(dir), "Berserk", "1.cbz", 1, "asura")
	manga, _, _ := m.Library.MangaBySource("asura", "berserk")
	plan, err := m.PlanMove(context.Background(), manga, libmangal.ProviderInfo{ID: "pill", Name: "Mangapill"}, &dirManga{info: mangadata.MangaInfo{ID: "1", Title: "Berserk"}}, MoveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan.Manga.ID = 999 // no such manga: the source can't be added
	if err := m.ApplyMove(plan); err == nil {
		t.Fatal("no error")
	}
	if info, err := libmangal.ReadMangaDirInfo(m.FS, dir); err != nil || info.Provider != "asura" {
		t.Errorf("marker %+v, %v", info, err)
	}
	if _, err := os.Stat(plan.Dir); !os.IsNotExist(err) {
		t.Errorf("new folder left: %v", err)
	}
}

// TestMoveFolderLines is the wording check, of the renderer; the other tests check fields.
func TestMoveFolderLines(t *testing.T) {
	marker := &libmangal.MangaDirInfo{}
	plan := MovePlan{Root: "/dl", From: "/dl/Asura/Berserk", Dir: "/dl/Pill/Berserk", Marker: marker, Full: true, NameFromMetadata: true,
		Provider: libmangal.ProviderInfo{Name: "Mangapill"}, ProviderDirName: "mango-pill"}
	if got := strings.Join(plan.FolderLines(), "\n"); got != "folder:\n  from Asura/Berserk\n  to   Pill/Berserk\n  name unchanged: it comes from the metadata\n"+
		"  Pill is Mangapill's old directory name, downloads use it too; a library rename renames it to mango-pill" {
		t.Errorf("metadata name: %q", got)
	}
	plan.NameFromMetadata = false
	plan.Dir = plan.From
	if got := strings.Join(plan.FolderLines(), "\n"); got != "folder: stays Asura/Berserk (name unchanged)" {
		t.Errorf("same name: %q", got)
	}
	plan.SourceOnly = true
	if got := strings.Join(plan.FolderLines(), "\n"); got != "folder: stays Asura/Berserk" {
		t.Errorf("default: %q", got)
	}
}

// TestMoveOldProviderDir: only the provider's old directory exists, the folder goes there
// (as downloads do) and the plan names the current one.
func TestMoveOldProviderDir(t *testing.T) {
	root := t.TempDir()
	m := newMover(t, root)
	m.ProviderName = func(p libmangal.ProviderInfo) string { return p.ID }
	dir := filepath.Join(root, "mango-mangadex", "Clones")
	touch(t, filepath.Join(dir, "1.cbz"))
	touch(t, filepath.Join(root, "mango-mangasee", "Other", "1.cbz"))
	record(t, m.Library, filepath.Dir(dir), "Clones", "1.cbz", 1, "mango-mangadex")
	manga, _, _ := m.Library.MangaBySource("mango-mangadex", "berserk")
	weeb := libmangal.ProviderInfo{ID: "mango-weebcentral", Name: "Weeb Central", History: []libmangal.ProviderAlias{{ID: "mango-mangasee", Name: "MangaSee"}}}
	plan, err := m.PlanMove(context.Background(), manga, weeb, &dirManga{info: mangadata.MangaInfo{ID: "01J", Title: "Clones"}}, MoveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Dir != filepath.Join(root, "mango-mangasee", "Clones") || plan.ProviderDirName != "mango-weebcentral" {
		t.Fatalf("plan %s, %q", plan.Dir, plan.ProviderDirName)
	}
}

func reasonCodes(o Outcome) []string {
	var codes []string
	for _, r := range o.Reasons {
		codes = append(codes, r.Code)
	}
	return codes
}
