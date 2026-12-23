package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// TrashDir is the trash under the download directory: what merges replace goes there,
// for the user to empty.
const TrashDir = ".mangal-trash"

// TrashBatch is what was trashed at once (e.g. by a merge).
type TrashBatch struct {
	Name  string
	Path  string
	Files int
	Size  int64
	// Folders are the folders its files were in, by path.
	Folders []TrashFolder
	// Op is the operation that trashed it, nil when none is known.
	Op *storage.Op `json:",omitempty"`
}

// TrashFolder is a folder of a trash batch: a manga's, the hidden ones in it (.versions,
// .covers) included.
type TrashFolder struct {
	// Path is relative to the batch, "" for the batch itself.
	Path string
	// Chapters are how many of the files are chapters (or versions of them).
	Chapters, Files int
	Size            int64
	// List are its files, only when asked for one batch (TrashFiles).
	List []TrashFile `json:",omitempty"`
}

// TrashFile is a file in the trash, Path relative to its folder.
type TrashFile struct {
	Path string
	Size int64
}

// newTrashBatch names a batch after when it was made.
func newTrashBatch() string {
	return time.Now().Format("2006-01-02 15-04-05")
}

// moveToTrash moves path into the trash batch of root, keeping its path relative to root
// (outside root, its parent folder's name and its own). Nothing in the trash is
// overwritten: a name already taken gets a number.
func moveToTrash(ctx context.Context, fsys afero.Fs, j Journal, root, batch, path string, modes Modes) error {
	to := inTrash(root, batch, path)
	isDir, err := afero.DirExists(fsys, path)
	if err != nil {
		return err
	}
	// a folder already in the batch (e.g. a volume with a trashed chapter) gets the rest
	if exists, _ := afero.DirExists(fsys, to); isDir && exists {
		entries, err := afero.ReadDir(fsys, path)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := moveToTrash(ctx, fsys, j, root, batch, filepath.Join(path, e.Name()), modes); err != nil {
				return err
			}
		}
		return removeDir(fsys, j, path)
	}
	to, err = freeName(fsys, to, isDir, nil)
	if err != nil {
		return err
	}
	return moveFile(ctx, fsys, j, path, to, modes)
}

// inTrash is where path goes in the trash batch of root: its path relative to root (outside
// root, its parent folder's name and its own).
func inTrash(root, batch, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		rel = filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
	}
	return filepath.Join(root, TrashDir, batch, rel)
}

// freeName is path, or path with a number (before a file's extension) if it's taken: it
// exists, or taken has it (may be nil).
func freeName(fsys afero.Fs, path string, isDir bool, taken map[string]bool) (string, error) {
	ext := ""
	if !isDir {
		ext = filepath.Ext(path)
	}
	base := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		exists, err := afero.Exists(fsys, path)
		if err != nil || !exists && !taken[path] {
			return path, err
		}
		path = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
}

// Trash lists the trash batches of root, oldest first.
func Trash(fsys afero.Fs, root string) ([]TrashBatch, error) {
	dir := filepath.Join(root, TrashDir)
	entries, err := afero.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var batches []TrashBatch
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := trashBatch(fsys, filepath.Join(dir, e.Name()), false)
		if err != nil {
			return nil, err
		}
		batches = append(batches, b)
	}
	return batches, nil
}

// TrashFiles is the trash batch of root named name with its files (TrashFolder.List),
// false when there's none.
func TrashFiles(fsys afero.Fs, root, name string) (TrashBatch, bool, error) {
	dir := filepath.Join(root, TrashDir)
	// only a name there is: never a path out of the trash
	entries, err := afero.ReadDir(fsys, dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return TrashBatch{}, false, err
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() == name {
			b, err := trashBatch(fsys, filepath.Join(dir, name), true)
			return b, err == nil, err
		}
	}
	return TrashBatch{}, false, nil
}

func trashBatch(fsys afero.Fs, path string, list bool) (TrashBatch, error) {
	b := TrashBatch{Name: filepath.Base(path), Path: path}
	folders := map[string]*TrashFolder{}
	err := afero.Walk(fsys, path, func(file string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(path, file)
		if err != nil {
			return err
		}
		dir := filepath.Dir(rel)
		for strings.HasPrefix(filepath.Base(dir), ".") && dir != "." {
			dir = filepath.Dir(dir)
		}
		inside, err := filepath.Rel(dir, rel)
		if err != nil {
			return err
		}
		if dir == "." {
			dir = ""
		}
		f := folders[dir]
		if f == nil {
			f = &TrashFolder{Path: dir}
			folders[dir] = f
		}
		if chapterExt(file) != "" {
			f.Chapters++
		}
		f.Files++
		f.Size += info.Size()
		if list {
			f.List = append(f.List, TrashFile{Path: inside, Size: info.Size()})
		}
		b.Files++
		b.Size += info.Size()
		return nil
	})
	for _, dir := range slices.Sorted(maps.Keys(folders)) {
		b.Folders = append(b.Folders, *folders[dir])
	}
	return b, err
}

// TrashOps sets the batches' operations (TrashBatch.Op).
func (u Undoer) TrashOps(root string, batches []TrashBatch) error {
	if len(batches) == 0 {
		return nil
	}
	trash := filepath.Join(root, TrashDir) + string(filepath.Separator)
	moves, err := u.Journal.MovesInto(trash)
	if err != nil {
		return err
	}
	byBatch := map[string]int64{}
	for _, m := range moves {
		name, _, _ := strings.Cut(strings.TrimPrefix(m.Dest, trash), string(filepath.Separator))
		byBatch[name] = m.Op
	}
	for i, b := range batches {
		id, ok := byBatch[b.Name]
		if !ok {
			continue
		}
		op, ok, err := u.Journal.Op(id)
		if err != nil {
			return err
		}
		if ok {
			batches[i].Op = &op
		}
	}
	return nil
}

// EmptyTrash deletes everything in the trash of root.
func EmptyTrash(fsys afero.Fs, root string) error {
	return fsys.RemoveAll(filepath.Join(root, TrashDir))
}

// NeedTrash are the operations not undone yet whose undo needs files in the trash of
// root: emptying it blocks their undo.
func (u Undoer) NeedTrash(root string) ([]storage.Op, error) {
	ops, err := u.Journal.Ops(0)
	if err != nil {
		return nil, err
	}
	trash := filepath.Join(root, TrashDir)
	var need []storage.Op
	for _, op := range ops {
		if !op.Undone.IsZero() {
			continue
		}
		steps, err := u.Journal.Steps(op)
		if err != nil {
			return nil, err
		}
		for _, s := range steps {
			if _, in := under(trash, s.Dest); s.Kind == storage.StepMove && in {
				need = append(need, op)
				break
			}
		}
	}
	return need, nil
}
