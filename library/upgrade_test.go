package library

import (
	"path/filepath"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func TestUpgrade(t *testing.T) {
	root := t.TempDir()
	lib := newLibrary(t)
	fsys := afero.NewOsFs()
	for _, dir := range []string{"Overgeared", "Solo"} {
		if err := lib.RememberMangaDir(root, dir, libmangal.MangaDirInfo{}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, dir, "[0001.0] One.cbz")
		writeCBZ(t, path, "1")
		if err := lib.RecordDownload(root, dir, storage.Download{Path: path, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	og, _, _ := lib.MangaByFolder(root, "Overgeared")
	// 5.29.3's backfill: a source its downloads didn't get
	if _, err := lib.DB.Exec(`INSERT INTO library_sources (provider, manga_id, manga, title) VALUES ('p', 'og', ?, 'Overgeared')`, og.ID); err != nil {
		t.Fatal(err)
	}
	mangas, _ := lib.Mangas()
	plan, err := PlanUpgrade(lib, mangas)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Kinds) != 3 || plan.Kinds[0].Kind != UpgradeOrigin || plan.Kinds[0].Chapters != 1 || plan.Kinds[1].Chapters != 2 || plan.Unfillable != 1 || plan.UpToDate != 0 {
		t.Fatalf("plan %+v", plan)
	}
	if err := ApplyUpgrade(fsys, lib, plan, nil); err != nil {
		t.Fatal(err)
	}
	mangas, _ = lib.Mangas()
	plan, _ = PlanUpgrade(lib, mangas)
	if len(plan.Kinds) != 0 || plan.Unfillable != 1 || plan.UpToDate != 1 {
		t.Errorf("after %+v", plan)
	}
	if d, _ := lib.Downloads(og.ID); d[0].Provider != "p" || d[0].Hash == "" || d[0].Writer != "" {
		t.Errorf("upgraded %+v", d[0])
	}
}
