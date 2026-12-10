package library

import (
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
)

func TestOldTags(t *testing.T) {
	fsys := afero.NewMemMapFs()
	for _, d := range []string{
		"/lib/One Piece (2021) [mpid-100310]",
		"/lib/Kept (2020) [alid-1]",
		"/lib/Odd (2020) [zzid-1]",
		"/lib/Taken (2020) [fcid-7]", "/lib/Taken (2020) [flamecomics-7]",
	} {
		if err := fsys.MkdirAll(filepath.Join(d, "c1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := afero.WriteFile(fsys, filepath.Join(d, "c1", "1.cbz"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	renames, err := OldTags(fsys, "/lib", false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Rename{}
	for _, r := range renames {
		got[filepath.Base(r.From)] = r
	}
	if r := got["One Piece (2021) [mpid-100310]"]; filepath.Base(r.To) != "One Piece (2021) [mangaplus-100310]" || r.Skip != "" {
		t.Errorf("mangaplus: %+v", r)
	}
	if r := got["Taken (2020) [fcid-7]"]; r.Skip == "" {
		t.Errorf("taken: %+v", r)
	}
	if len(renames) != 2 {
		t.Errorf("%+v", renames)
	}
}
