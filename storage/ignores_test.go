package storage

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
)

func TestHealthIgnores(t *testing.T) {
	data, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	h := HealthIgnores{DB: data}
	if err := h.Dismiss(HealthIgnore{Check: "M3", Subject: "manga/5/al", Message: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Dismiss(HealthIgnore{Check: "M3", Subject: "manga/5/al", Message: "y"}); err != nil {
		t.Fatal(err)
	}
	list, err := h.List()
	if err != nil || len(list) != 1 || list[0].Message != "y" || list[0].Dismissed.IsZero() {
		t.Fatalf("list %+v, %v", list, err)
	}
	if ok, err := h.Undismiss("M3", "manga/5/al"); !ok || err != nil {
		t.Errorf("undismiss: %v, %v", ok, err)
	}
	if ok, _ := h.Undismiss("M3", "manga/5/al"); ok {
		t.Error("undismissed twice")
	}
}

// TestRemovedMangaForgetsDismissals: a new manga reusing a removed one's id doesn't inherit
// its dismissed findings.
func TestRemovedMangaForgetsDismissals(t *testing.T) {
	data, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	library := Library{DB: data}
	h := HealthIgnores{DB: data}
	add := func(title string) int64 {
		t.Helper()
		if err := library.RememberMangaDir("/lib", title, libmangal.MangaDirInfo{Manga: mangadata.MangaInfo{Title: title}}); err != nil {
			t.Fatal(err)
		}
		m, ok, err := library.MangaByFolder("/lib", title)
		if err != nil || !ok {
			t.Fatalf("%s: %v %v", title, ok, err)
		}
		return m.ID
	}
	id := add("Berserk")
	subject := fmt.Sprintf("manga/%d", id)
	for _, i := range []HealthIgnore{{Check: "M3", Subject: subject}, {Check: "M5", Subject: subject + "/al"}, {Check: "M3", Subject: fmt.Sprintf("manga/%d0", id)}} {
		if err := h.Dismiss(i); err != nil {
			t.Fatal(err)
		}
	}
	if err := library.RemoveManga(id); err != nil {
		t.Fatal(err)
	}
	list, err := h.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Subject != fmt.Sprintf("manga/%d0", id) {
		t.Errorf("left %+v, want only the other manga's", list)
	}
	if again := add("Vagabond"); again != id {
		t.Logf("id %d not reused (%d)", id, again)
	}
}

// TestMigrateOldIDsIgnores: dismissals naming an old provider id move to the new one, one
// under the new id wins.
func TestMigrateOldIDsIgnores(t *testing.T) {
	cache, data := openBoth(t)
	st := Storage{Cache: cache, Data: data}
	ignores := HealthIgnores{DB: data}
	// FindOldIDs lists an old id with data
	if err := st.Bindings().Set(Binding{Provider: "mango-mangasee", MangaID: "berserk", Source: "al", ID: "1", Updated: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	for _, i := range []HealthIgnore{
		{Check: "L11", Subject: "manga/5/mango-mangasee/berserk", Message: "old"},
		{Check: "W7", Subject: "provider/mango-mangasee", Message: "old"},
		{Check: "W7", Subject: "provider/mango-weebcentral", Message: "new"},
		{Check: "L13", Subject: "provider manga/mango-mangasee berserk"},
		{Check: "M1", Subject: "manga/7"},
	} {
		i.Dismissed = time.Unix(1, 0)
		if err := ignores.Dismiss(i); err != nil {
			t.Fatal(err)
		}
	}
	oldIDs, err := st.FindOldIDs([]libmangal.ProviderLoader{loader{weebCentral}})
	if err != nil || len(oldIDs) != 1 {
		t.Fatalf("%+v, %v", oldIDs, err)
	}
	if err := st.MigrateOldIDs(oldIDs); err != nil {
		t.Fatal(err)
	}
	list, _ := ignores.List()
	var got []string
	for _, i := range list {
		got = append(got, i.Check+" "+i.Subject+" "+i.Message)
	}
	want := []string{"L11 manga/5/mango-weebcentral/berserk old", "L13 provider manga/mango-weebcentral berserk ", "M1 manga/7 ", "W7 provider/mango-weebcentral new"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
