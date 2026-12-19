package storage

import (
	"path/filepath"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

func slugOf(t *testing.T, l Library, manga int64) SlugOrigin {
	t.Helper()
	all, err := l.SlugOrigins()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range all {
		if o.Manga == manga {
			return o
		}
	}
	t.Fatalf("no slug for manga %d", manga)
	return SlugOrigin{}
}

func TestSlug(t *testing.T) {
	for title, want := range map[string]string{
		"Shingeki no Kyojin": "shingeki-no-kyojin",
		"Ōkami-san & Kōhai!": "okami-san-and-kohai",
		"!!!":                "",
		"Tensei Kizoku, Kantei Skill de Nariagaru ~Jakushou Ryouchi o Uketsuida node~": "tensei-kizoku-kantei-skill-de-nariagaru-jakushou-ryouchi-o",
	} {
		if got := Slug(title); got != want {
			t.Errorf("Slug(%q) = %q, want %q", title, got, want)
		}
	}
}

// the migration fills every manga: its source's title, else its own
func TestSlugsMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	old, err := Open(path, dataMigrations[:66]) // before librarySlugs
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO library_mangas (id, title, parent, dir) VALUES (1, 'Attack on Titan', '/lib', 'AoT'), (2, 'Kill la Kill', '/lib', 'KLK')`,
		`INSERT INTO library_sources (provider, manga_id, manga, title) VALUES ('p', 'x', 1, 'Shingeki no Kyojin')`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	l := Library{DB: data}
	if o := slugOf(t, l, 1); o.Slug != "shingeki-no-kyojin" || o.Kind != SlugProvider || o.Source == nil || *o.Source != [2]string{"p", "x"} {
		t.Errorf("manga 1: %+v", o)
	}
	if o := slugOf(t, l, 2); o.Slug != "kill-la-kill" || o.Kind != SlugTitle || o.Source != nil {
		t.Errorf("manga 2: %+v", o)
	}
	if m, _, _ := l.MangaByID(1); m.Slug != "shingeki-no-kyojin" {
		t.Errorf("Manga.Slug %q", m.Slug)
	}
}

// the slug follows the main metadata: bound, its title changed, unbound; the rows it
// links to going away set the links to null
func TestSlugFollowsMetadata(t *testing.T) {
	data := openData(t)
	l, bindings, titles := Library{DB: data}, Bindings{DB: data}, MetadataTitles{DB: data}
	info := libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "1", Title: "Attack on Titan"}}
	if err := l.RememberMangaDir("/lib", "AoT", info); err != nil {
		t.Fatal(err)
	}
	m, _, _ := l.MangaByFolder("/lib", "AoT")
	if o := slugOf(t, l, m.ID); o.Slug != "attack-on-titan" || o.Kind != SlugProvider {
		t.Fatalf("before: %+v", o)
	}
	// the metadata's title known, bound: metadata beats the provider
	if err := titles.Set(metadata.IDCodeAnilist, "16498", "Shingeki no Kyojin"); err != nil {
		t.Fatal(err)
	}
	if err := bindings.Set(Binding{Provider: "p", MangaID: "1", Source: metadata.IDCodeAnilist, ID: "16498"}); err != nil {
		t.Fatal(err)
	}
	o := slugOf(t, l, m.ID)
	if o.Slug != "shingeki-no-kyojin" || o.Kind != SlugMetadata || o.Binding == nil || *o.Binding != [3]string{"p", "1", "al"} || o.MetadataID != "16498" {
		t.Fatalf("bound: %+v", o)
	}
	// a changed title
	if err := titles.Set(metadata.IDCodeAnilist, "16498", "Shingeki no Kyojin: Final"); err != nil {
		t.Fatal(err)
	}
	if o := slugOf(t, l, m.ID); o.Slug != "shingeki-no-kyojin-final" {
		t.Errorf("retitled: %+v", o)
	}
	// rebound to an id whose title isn't known yet: the provider's until it is
	if err := bindings.Set(Binding{Provider: "p", MangaID: "1", Source: metadata.IDCodeAnilist, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if o := slugOf(t, l, m.ID); o.Kind != SlugProvider || o.Slug != "attack-on-titan" {
		t.Errorf("rebound: %+v", o)
	}
	if err := titles.Set(metadata.IDCodeAnilist, "1", "Other"); err != nil {
		t.Fatal(err)
	}
	if o := slugOf(t, l, m.ID); o.Kind != SlugMetadata || o.Slug != "other" {
		t.Errorf("rebound, titled: %+v", o)
	}
	// unbound
	if _, err := bindings.Remove("p", "1", metadata.IDCodeAnilist); err != nil {
		t.Fatal(err)
	}
	if o := slugOf(t, l, m.ID); o.Kind != SlugProvider || o.Binding != nil {
		t.Errorf("unbound: %+v", o)
	}

	// the foreign keys alone (no InTx, so nothing works it out again)
	if err := bindings.Set(Binding{Provider: "p", MangaID: "1", Source: metadata.IDCodeAnilist, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(`DELETE FROM metadata_bindings`); err != nil {
		t.Fatal(err)
	}
	if o := slugOf(t, l, m.ID); o.Kind != SlugMetadata || o.Binding != nil || o.MetadataID != "1" {
		t.Errorf("binding deleted: %+v", o)
	}
	if err := data.InTx(refreshSlugs); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(`DELETE FROM library_sources`); err != nil {
		t.Fatal(err)
	}
	if o := slugOf(t, l, m.ID); o.Kind != SlugProvider || o.Source != nil {
		t.Errorf("source deleted: %+v", o)
	}
	if err := l.RemoveMangas(m.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.SlugOrigins(); len(all) != 0 {
		t.Errorf("slugs of a removed manga: %+v", all)
	}
}

// a manga's own id (no binding row) gives the metadata without a link to a binding
func TestSlugOwnID(t *testing.T) {
	data := openData(t)
	l := Library{DB: data}
	info := libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{{Raw: "30002", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}}
	if err := l.RememberMangaDir("/lib", "Berserk", info); err != nil {
		t.Fatal(err)
	}
	if err := (MetadataTitles{DB: data}).Set(metadata.IDCodeAnilist, "30002", "Berserk"); err != nil {
		t.Fatal(err)
	}
	m, _, _ := l.MangaByFolder("/lib", "Berserk")
	if o := slugOf(t, l, m.ID); o.Kind != SlugMetadata || o.Slug != "berserk" || o.Binding != nil || o.MetadataSource != "al" {
		t.Errorf("%+v", o)
	}
}
