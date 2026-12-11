package core

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// an operation holds the library's lock while it runs
func TestOpsHoldTheLock(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.OpenData(filepath.Join(dir, storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	o := Ops{Storage: storage.Storage{Data: db}, BackupsDir: filepath.Join(dir, "backups"), Keep: 3}
	info, err := o.Run(context.Background(), "test", "a test", func(library.Journal) error {
		h, held, err := o.Storage.Watches().Holder(client.LibraryLockName, client.LibraryLockStale)
		if err != nil || !held || h.Purpose != "test" {
			t.Errorf("lock not held: %+v %t %v", h, held, err)
		}
		return nil
	})
	if err != nil || info.ID == 0 || info.Snapshot == "" {
		t.Fatalf("%+v %v", info, err)
	}
	if _, held, _ := o.Storage.Watches().Holder(client.LibraryLockName, client.LibraryLockStale); held {
		t.Error("still held")
	}
}
