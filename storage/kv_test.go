package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestKVDecode(t *testing.T) {
	db, err := OpenCache(filepath.Join(t.TempDir(), FilenameCache))
	if err != nil {
		t.Fatal(err)
	}
	type value struct {
		A string
		B int
	}
	kv := KV{DB: db, Table: TableOther, Owner: "x"}
	if err := kv.Set("k", value{A: "a"}); err != nil {
		t.Fatal(err)
	}
	// zero fields aren't encoded, what the caller had in them must not stay
	got := value{A: "stale", B: 7}
	if found, err := kv.Get("k", &got); err != nil || !found || got != (value{A: "a"}) {
		t.Errorf("got %+v, %t, %v", got, found, err)
	}

	// a value of another type (e.g. stored by an older mangal) is a miss
	var other []float64
	if found, err := kv.Get("k", &other); err != nil || found {
		t.Errorf("other type: %t, %v, want a miss", found, err)
	}
}

// TestKVUpdate: the changes of two stores on the same database (two processes) add up.
func TestKVUpdate(t *testing.T) {
	st, err := OpenCache(filepath.Join(t.TempDir(), FilenameCache))
	if err != nil {
		t.Fatal(err)
	}
	kv := KV{DB: st, Table: TableOther, Owner: "t"}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			var n int
			if err := kv.Update("n", &n, func() { n++ }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var n int
	if ok, err := kv.Get("n", &n); err != nil || !ok || n != 20 {
		t.Errorf("got %d %v %v", n, ok, err)
	}
}

// TestKVSecure: a secret store's replaced and deleted values leave neither the file nor
// the WAL; a plain store's stay (what secure_delete changes).
func TestKVSecure(t *testing.T) {
	for _, secure := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), FilenameCache)
		db, err := OpenCache(path)
		if err != nil {
			t.Fatal(err)
		}
		kv := KV{DB: db, Table: TableOther, Owner: "s", Secure: secure}
		if err := kv.Set("k", "first-SECRET-0123456789"); err != nil {
			t.Fatal(err)
		}
		if err := kv.Set("k", "second-SECRET-9876543210"); err != nil {
			t.Fatal(err)
		}
		if err := kv.Delete("k"); err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, f := range []string{path, path + "-wal"} {
			data, _ := os.ReadFile(f)
			for _, s := range []string{"first-SECRET", "second-SECRET"} {
				if bytes.Contains(data, []byte(s)) {
					found = append(found, filepath.Base(f)+": "+s)
				}
			}
		}
		if secure && len(found) > 0 {
			t.Errorf("secure store left %v", found)
		}
		if !secure && len(found) == 0 {
			t.Error("plain store left nothing: the test doesn't see what secure_delete erases")
		}
		_ = db.Close()
	}
}
