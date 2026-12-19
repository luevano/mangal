package storage

import (
	"path/filepath"
	"testing"
)

// profiles made through a token of nobody (token:<name>) have no owner after the
// migration; users' and global ones stay
func TestProfilesTokenOwners(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	old, err := Open(path, dataMigrations[:64]) // before profilesTokenOwners
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO processing_profiles (user, name, processing, created, updated) VALUES
	('token:config', 'A', '{}', 1, 1), ('david', 'B', '{}', 1, 1), ('', 'C', '{}', 1, 1), ('token:x', 'A', '{}', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	list, err := Profiles{DB: data}.ListAll()
	if err != nil || len(list) != 4 {
		t.Fatalf("profiles %+v %v", list, err)
	}
	want := []struct {
		user      string
		ownerless bool
	}{{"", false}, {"david", false}, {"", true}, {"", true}}
	for i, p := range list {
		if p.User != want[i].user || p.Ownerless != want[i].ownerless {
			t.Errorf("profile %s: %q ownerless %t", p.Name, p.User, p.Ownerless)
		}
	}
}
