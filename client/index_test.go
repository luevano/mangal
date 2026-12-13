package client

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func TestLibraryIndexSkipsTemp(t *testing.T) {
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	lib := storage.Library{DB: db}
	temp := filepath.Join(t.TempDir(), "mangal-1000")
	index := libraryIndex{library: lib, temp: temp}

	info := libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "m", Title: "M"}}
	// a chapter read without downloading it
	if err := index.RememberMangaDir(filepath.Join(temp, "p"), "M", info); err != nil {
		t.Fatal(err)
	}
	if mangas, err := lib.Mangas(); err != nil || len(mangas) != 0 {
		t.Fatalf("temp folder in the library: %v, %v", mangas, err)
	}

	// a real download is remembered
	root := filepath.Join(t.TempDir(), "downloads")
	if err := index.RememberMangaDir(root, "M", info); err != nil {
		t.Fatal(err)
	}
	if name, found, err := index.FindMangaDir(root, libmangal.ProviderInfo{ID: "p"}, info); err != nil || !found || name != "M" {
		t.Errorf("download folder: %q, %v, %v", name, found, err)
	}
	// "mangal-1000x" isn't inside the temp dir
	if index.inTemp(temp+"x") || !index.inTemp(filepath.Join(temp, "a", "b")) {
		t.Error("inTemp")
	}
}

// a download's .libmangal.json gets the bindings' ids and the provider's reported ones
func TestLibraryIndexMangaDirInfo(t *testing.T) {
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	lib := storage.Library{DB: db}
	index := libraryIndex{library: lib, temp: t.TempDir()}
	if err := (storage.Bindings{DB: db}).Set(storage.Binding{Provider: "p", MangaID: "m", Source: metadata.IDCodeKitsu, ID: "5"}); err != nil {
		t.Fatal(err)
	}
	mu := metadata.ID{Raw: "9", Source: metadata.IDSourceMangaUpdates, Code: metadata.IDCodeMangaUpdates}
	reported.Store(reportedKey("p", "m"), []metadata.ID{mu})
	t.Cleanup(func() { reported.Delete(reportedKey("p", "m")) })

	al := metadata.ID{Raw: "1", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}
	info := libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "m"}, MetadataIDs: []metadata.ID{al}}
	got, err := index.MangaDirInfoContext(context.Background(), t.TempDir(), "M", info)
	want := []metadata.ID{al, {Raw: "5", Source: metadata.IDSourceKitsu, Code: metadata.IDCodeKitsu}, mu}
	if err != nil || !slices.Equal(got.MetadataIDs, want) {
		t.Errorf("got %+v, %v, want %+v", got.MetadataIDs, err, want)
	}
}

type dirManga struct {
	info mangadata.MangaInfo
	meta metadata.Metadata
}

func (m *dirManga) String() string                     { return m.info.Title }
func (m *dirManga) Info() mangadata.MangaInfo          { return m.info }
func (m *dirManga) Metadata() metadata.Metadata        { return m.meta }
func (m *dirManga) SetMetadata(meta metadata.Metadata) { m.meta = meta }

type dirVolume struct{ manga *dirManga }

func (v dirVolume) String() string             { return "1" }
func (v dirVolume) Info() mangadata.VolumeInfo { return mangadata.VolumeInfo{Number: 1} }
func (v dirVolume) Manga() mangadata.Manga     { return v.manga }

type dirChapter struct{ volume dirVolume }

func (c dirChapter) String() string              { return "1" }
func (c dirChapter) Info() mangadata.ChapterInfo { return mangadata.ChapterInfo{Title: "1", Number: 1} }
func (c dirChapter) Volume() mangadata.Volume    { return c.volume }

// a provider's manga added in its own folder downloads there, not into the folder of the
// same manga (a shared metadata id) from another provider (MANGA-123)
func TestLibraryIndexAddedOwnFolder(t *testing.T) {
	ctx := context.Background()
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	lib := storage.Library{DB: db}
	index := libraryIndex{library: lib, temp: t.TempDir()}
	root := t.TempDir()
	meta := &mangadata.Metadata{EnglishTitle: "Dark Gathering", AuthorList: []string{"Kenichi"}, DateStart: metadata.Date{Year: 2018, Month: 1, Day: 1},
		PublicationStatus: metadata.StatusReleasing, ProviderID: "dg", ProviderIDCode: "p",
		OtherIDs: []metadata.ID{{Raw: "1", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}}

	// provider a's manga, downloaded
	a := libmangal.NewMangaDirInfo(libmangal.ProviderInfo{ID: "a"}, &dirManga{info: mangadata.MangaInfo{ID: "x", Title: "Dark Gathering"}, meta: meta})
	fsys := afero.NewOsFs()
	if err := fsys.Mkdir(filepath.Join(root, "Dark Gathering"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := libmangal.WriteMangaDirInfo(fsys, filepath.Join(root, "Dark Gathering"), a, 0o644); err != nil {
		t.Fatal(err)
	}
	if len(a.MetadataIDs) == 0 {
		t.Fatal("no metadata ids")
	}
	if err := index.RememberMangaDir(root, "Dark Gathering", a); err != nil {
		t.Fatal(err)
	}
	// provider b's, added in its own folder
	if err := (storage.Bindings{DB: db}).Set(storage.Binding{Provider: "b", MangaID: "y", Source: metadata.IDCodeAnilist, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.AddPlanned(root, "Dark Gathering (b)", storage.Source{Provider: "b", MangaID: "y", Title: "Dark Gathering"}, nil); err != nil {
		t.Fatal(err)
	}

	index.fs, index.dirMode = fsys, 0o755
	options := libmangal.DefaultClientOptions()
	options.MangaDirIndex = index
	options.MangaNameOf = func(in libmangal.NameInput) string { return in.Manga.Title + " (" + in.Provider.ID + ")" }
	cl, err := libmangal.NewClientContext(ctx, fakeLoader{id: "b"}, options)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	down := libmangal.DefaultDownloadOptions()
	down.Directory, down.CreateProviderDir, down.CreateMangaDir, down.ReuseMangaDir = root, false, true, true
	chapter := dirChapter{volume: dirVolume{manga: &dirManga{info: mangadata.MangaInfo{ID: "y", Title: "Dark Gathering"}, meta: meta}}}
	dir, err := cl.ChapterDirContext(ctx, chapter, down)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "Dark Gathering (b)"); dir != want {
		t.Errorf("chapter dir %s, want %s", dir, want)
	}
}
