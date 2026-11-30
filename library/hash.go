package library

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path/filepath"

	"github.com/spf13/afero"
)

// FileHash is a chapter file's content hash: sha256 (hex) of the file, or of a directory's
// files (the images format) in name order; size and mtime are the file's (the directory's
// files' total and latest) when hashed.
type FileHash struct {
	Hash  string
	Size  int64
	MTime int64
}

// StatFile is the chapter file's size and modification time as FileHash has them, and its
// files (the directory's, for the images format).
func StatFile(fsys afero.Fs, path string) (FileHash, []string, error) {
	info, err := fsys.Stat(path)
	if err != nil {
		return FileHash{}, nil, err
	}
	if !info.IsDir() {
		return FileHash{Size: info.Size(), MTime: info.ModTime().Unix()}, []string{path}, nil
	}
	entries, err := afero.ReadDir(fsys, path)
	if err != nil {
		return FileHash{}, nil, err
	}
	var out FileHash
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(path, e.Name()))
			out.Size += e.Size()
			out.MTime = max(out.MTime, e.ModTime().Unix())
		}
	}
	return out, files, nil
}

// HashFile hashes the chapter file at path. sha256: in the standard library, hardware
// accelerated on current CPUs, so reading the file is the cost either way.
func HashFile(fsys afero.Fs, path string) (FileHash, error) {
	out, files, err := StatFile(fsys, path)
	if err != nil {
		return FileHash{}, err
	}
	h := sha256.New()
	for _, name := range files {
		f, err := fsys.Open(name)
		if err != nil {
			return FileHash{}, err
		}
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return FileHash{}, err
		}
	}
	out.Hash = hex.EncodeToString(h.Sum(nil))
	return out, nil
}

// Same is true when the file's size and modification time are what was hashed: it's not
// read again.
func (h FileHash) Same(size, mtime int64) bool {
	return h.Hash != "" && h.Size == size && h.MTime == mtime
}
