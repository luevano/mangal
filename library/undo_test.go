package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// journaled runs do as an operation of a fresh data database, with a snapshot.
func journaled(t *testing.T, do func(j Journal) error) Undoer {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.OpenData(filepath.Join(dir, storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	snap, err := db.Snapshot(filepath.Join(dir, "backups"), "test")
	if err != nil {
		t.Fatal(err)
	}
	j := storage.Journal{DB: db}
	op, err := j.Begin("test", "a test", snap)
	if err != nil {
		t.Fatal(err)
	}
	err = do(op)
	if err := op.Finish(err); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return Undoer{FS: afero.NewOsFs(), Journal: j, Modes: DefaultModes}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestUndoRename(t *testing.T) {
	root := t.TempDir()
	fsys := afero.NewOsFs()
	touch(t, filepath.Join(root, "Old", "A", "1.cbz"))
	touch(t, filepath.Join(root, "Old", "B", "1.cbz"))
	if err := os.MkdirAll(filepath.Join(root, "New"), 0o755); err != nil {
		t.Fatal(err)
	}
	renames := []Rename{
		// into a new folder of a new parent
		{From: filepath.Join(root, "Old", "A"), To: filepath.Join(root, "Deep", "Er", "A")},
		// onto an empty folder (removed first)
		{From: filepath.Join(root, "Old", "B"), To: filepath.Join(root, "New")},
		{From: filepath.Join(root, "Old"), RemoveEmpty: true},
	}
	u := journaled(t, func(j Journal) error {
		return ApplyEach(fsys, j, renames, func(_ int, err error) error { return err })
	})
	if !exists(filepath.Join(root, "Deep", "Er", "A", "1.cbz")) || exists(filepath.Join(root, "Old")) {
		t.Fatal("not renamed")
	}

	plan, err := u.Plan(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Refusal(false); err != nil {
		t.Fatalf("refused: %v\n%s", err, strings.Join(plan.Lines(func(s string) string { return s }), "\n"))
	}
	res, err := u.Apply(plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Restored || len(res.Skipped) != 0 {
		t.Errorf("result %+v", res)
	}
	for _, path := range []string{
		filepath.Join(root, "Old", "A", "1.cbz"),
		filepath.Join(root, "Old", "B", "1.cbz"),
		filepath.Join(root, "New"),
	} {
		if !exists(path) {
			t.Errorf("%s not back", path)
		}
	}
	if exists(filepath.Join(root, "Deep")) {
		t.Error("the folders the rename made are left")
	}
	if _, err := u.Plan(0); err != ErrNothingToUndo {
		t.Errorf("undone twice: %v", err)
	}
}

func TestUndoNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	fsys := afero.NewOsFs()
	from, to := filepath.Join(root, "A"), filepath.Join(root, "B")
	touch(t, filepath.Join(from, "1.cbz"))
	u := journaled(t, func(j Journal) error { return moveFile(context.Background(), fsys, j, from, to, DefaultModes) })
	// something new where it was
	touch(t, filepath.Join(from, "new.cbz"))

	plan, err := u.Plan(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked()) != 1 || plan.Refusal(false) == nil {
		t.Fatalf("not blocked: %+v", plan.Steps)
	}
	if _, err := u.Apply(plan, false); err == nil {
		t.Fatal("applied without force")
	}
	res, err := u.Apply(plan, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 1 || !exists(filepath.Join(to, "1.cbz")) || !exists(filepath.Join(from, "new.cbz")) {
		t.Errorf("result %+v", res)
	}
}

// a change between the plan and the apply refuses before any file is moved back, not
// after (half undone, the database restore refused).
func TestUndoChangedSincePlan(t *testing.T) {
	root := t.TempDir()
	fsys := afero.NewOsFs()
	from, to := filepath.Join(root, "A"), filepath.Join(root, "B")
	touch(t, filepath.Join(from, "1.cbz"))
	u := journaled(t, func(j Journal) error { return moveFile(context.Background(), fsys, j, from, to, DefaultModes) })
	plan, err := u.Plan(0)
	if err != nil || plan.Refusal(false) != nil {
		t.Fatalf("plan: %v, %v", err, plan.Refusal(false))
	}
	if _, err := u.Journal.DB.Exec(`INSERT INTO library_mangas (title, parent, dir) VALUES ('T', ?, 'T')`, root); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Apply(plan, false); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Fatalf("applied: %v", err)
	}
	if !exists(filepath.Join(to, "1.cbz")) {
		t.Fatal("moved back before refusing")
	}
}

// a rename whose source is gone fails without a step left behind: its undo, and the
// undo of the operation before it, aren't blocked.
func TestUndoFailedRename(t *testing.T) {
	root := t.TempDir()
	fsys := afero.NewOsFs()
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	j := storage.Journal{DB: db}
	backups := t.TempDir()
	run := func(renames []Rename) error {
		t.Helper()
		snap, err := db.Snapshot(backups, "test")
		if err != nil {
			t.Fatal(err)
		}
		op, err := j.Begin("rename", "a test", snap)
		if err != nil {
			t.Fatal(err)
		}
		err = ApplyEach(fsys, op, renames, func(_ int, err error) error { return err })
		if err := op.Finish(err); err != nil {
			t.Fatal(err)
		}
		return err
	}
	touch(t, filepath.Join(root, "A", "1.cbz"))
	if err := run([]Rename{{From: filepath.Join(root, "A"), To: filepath.Join(root, "B")}}); err != nil {
		t.Fatal(err)
	}
	gone := []Rename{{From: filepath.Join(root, "Gone"), To: filepath.Join(root, "New", "Gone")}}
	if err := run(gone); err == nil {
		t.Fatal("renamed what isn't there")
	}

	u := Undoer{FS: fsys, Journal: j, Modes: DefaultModes}
	for _, want := range []string{"failed", "earlier"} {
		plan, err := u.Plan(0)
		if err != nil {
			t.Fatal(err)
		}
		if err := plan.Refusal(false); err != nil {
			t.Fatalf("%s op refused: %v\n%s", want, err, strings.Join(plan.Lines(func(s string) string { return s }), "\n"))
		}
		if _, err := u.Apply(plan, false); err != nil {
			t.Fatal(err)
		}
	}
	if !exists(filepath.Join(root, "A", "1.cbz")) || exists(filepath.Join(root, "B")) || exists(filepath.Join(root, "New")) {
		t.Error("not undone")
	}
}

func TestUndoMarker(t *testing.T) {
	dir := t.TempDir()
	fsys := afero.NewOsFs()
	marker := filepath.Join(dir, libmangal.FilenameMangaDirInfo)
	info := libmangal.MangaDirInfo{Provider: "p"}
	info.Manga.ID = "1"
	info.Manga.Title = "T"

	// a new marker is removed
	u := journaled(t, func(j Journal) error { return writeDirInfo(fsys, j, dir, info, 0o644) })
	plan, err := u.Plan(0)
	if err != nil || len(plan.Steps) != 1 || plan.Steps[0].Action != UndoRemove {
		t.Fatalf("plan %+v, %v", plan.Steps, err)
	}
	if _, err := u.Apply(plan, false); err != nil || exists(marker) {
		t.Fatalf("marker left: %v", err)
	}

	// a rewritten one gets its content back, unless it changed since
	if err := os.WriteFile(marker, []byte(`{"provider":"old"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	u = journaled(t, func(j Journal) error { return writeDirInfo(fsys, j, dir, info, 0o644) })
	if err := os.WriteFile(marker, []byte(`{"provider":"download"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if plan, _ := u.Plan(0); len(plan.Blocked()) != 1 {
		t.Fatalf("changed marker not blocked: %+v", plan.Steps)
	}
	if err := libmangal.WriteMangaDirInfo(fsys, dir, info, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, _ = u.Plan(0)
	if _, err := u.Apply(plan, false); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(marker); string(data) != `{"provider":"old"}` {
		t.Errorf("marker %s", data)
	}
}

func TestUndoTrash(t *testing.T) {
	root := t.TempDir()
	fsys := afero.NewOsFs()
	touch(t, filepath.Join(root, "M", "Vol. 1", "a.cbz"))
	touch(t, filepath.Join(root, "M", "Vol. 1", "b.cbz"))
	u := journaled(t, func(j Journal) error {
		// the folder joins its chapter already in the batch
		if err := moveToTrash(context.Background(), fsys, j, root, "batch", filepath.Join(root, "M", "Vol. 1", "a.cbz"), DefaultModes); err != nil {
			return err
		}
		return moveToTrash(context.Background(), fsys, j, root, "batch", filepath.Join(root, "M", "Vol. 1"), DefaultModes)
	})
	plan, err := u.Plan(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Apply(plan, false); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(root, "M", "Vol. 1", "a.cbz")) || !exists(filepath.Join(root, "M", "Vol. 1", "b.cbz")) {
		t.Error("not back from the trash")
	}
	if exists(filepath.Join(root, TrashDir)) {
		t.Error("trash folders left")
	}
}

func TestNeedTrash(t *testing.T) {
	root := t.TempDir()
	fsys := afero.NewOsFs()
	touch(t, filepath.Join(root, "M", "a.cbz"))
	u := journaled(t, func(j Journal) error {
		return moveToTrash(context.Background(), fsys, j, root, "batch", filepath.Join(root, "M", "a.cbz"), DefaultModes)
	})
	need, err := u.NeedTrash(root)
	if err != nil || len(need) != 1 || need[0].Kind != "test" {
		t.Fatalf("need %+v, %v", need, err)
	}
	touch(t, filepath.Join(root, TrashDir, "batch", "M", VersionsDir, "1-aa.cbz"))
	touch(t, filepath.Join(root, TrashDir, "old", "cover.jpg"))
	list, err := Trash(fsys, root)
	if err == nil {
		err = u.TrashOps(root, list)
	}
	if err != nil || len(list) != 2 || list[0].Op == nil || list[0].Op.ID != need[0].ID || list[1].Op != nil ||
		len(list[0].Folders) != 1 || list[0].Folders[0].Path != "M" || list[0].Folders[0].Chapters != 2 || list[0].Folders[0].List != nil || list[1].Folders[0].Path != "" {
		t.Errorf("trash %+v, %v", list, err)
	}
	b, ok, err := TrashFiles(fsys, root, "batch")
	if err != nil || !ok || len(b.Folders[0].List) != 2 || b.Folders[0].List[0].Path != filepath.Join(VersionsDir, "1-aa.cbz") {
		t.Errorf("batch %+v %v, %v", b, ok, err)
	}
	for _, name := range []string{"none", "..", "../M", ""} {
		if _, ok, err := TrashFiles(fsys, root, name); ok || err != nil {
			t.Errorf("batch %q: %v, %v", name, ok, err)
		}
	}
	os.RemoveAll(filepath.Join(root, TrashDir, "batch", "M", VersionsDir))
	os.RemoveAll(filepath.Join(root, TrashDir, "old"))
	plan, _ := u.Plan(0)
	if _, err := u.Apply(plan, false); err != nil {
		t.Fatal(err)
	}
	if need, err := u.NeedTrash(root); err != nil || len(need) != 0 {
		t.Errorf("after the undo: %+v, %v", need, err)
	}
}
