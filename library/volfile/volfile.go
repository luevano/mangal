// Package volfile is the files with a whole volume in them (MANGA-149), and a filesystem that
// shows the chapters inside as files: "Manga Vol. 3.cbz/02 [0019.0] Title.cbz" is a CBZ made
// of the volume's own bytes, nothing extracted. So whatever reads chapters by path (the
// reader, scans, hashes, OPDS) reads a packed one as any other.
package volfile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/spf13/afero"
)

// ManifestName is the entry that says what's in a volume file.
const ManifestName = "mangal-volume.json"

// ErrPacked is changing a chapter that's only inside its volume's file.
var ErrPacked = errors.New("the chapter is packed in its volume's file: take it out first")

// Manifest is what a volume file was made of.
type Manifest struct {
	Version int     `json:"version"`
	Volume  float32 `json:"volume"`
	Title   string  `json:"title,omitempty"`
	// Chapters are in reading order.
	Chapters []Chapter `json:"chapters"`
}

// Chapter is a chapter inside a volume file.
type Chapter struct {
	// Dir is the folder of its pages in the file.
	Dir      string  `json:"dir"`
	Number   float32 `json:"number"`
	Title    string  `json:"title,omitempty"`
	Provider string  `json:"provider,omitempty"`
	MangaID  string  `json:"manga_id,omitempty"`
	URL      string  `json:"url,omitempty"`
	// Volume is the one its site has it in.
	Volume float32 `json:"site_volume,omitempty"`
	Pages  int     `json:"pages"`
	// ComicInfo is its own ComicInfo.xml.
	ComicInfo string `json:"comic_info,omitempty"`
}

// Name is the chapter's file name inside the volume file.
func (c Chapter) Name() string { return c.Dir + ".cbz" }

// Split is the volume file and the chapter's name in it of a path into one, false for any
// other path.
func Split(p string) (file, inner string, ok bool) {
	dir, base := filepath.Split(p)
	dir = strings.TrimRight(dir, `/\`)
	switch strings.ToLower(filepath.Ext(dir)) {
	case ".cbz", ".zip":
		return dir, base, strings.EqualFold(filepath.Ext(base), ".cbz")
	}
	return "", "", false
}

// ReadManifest is the volume file's manifest, false when the archive isn't one.
func ReadManifest(r *zip.Reader) (Manifest, bool, error) {
	for _, f := range r.File {
		if f.Name != ManifestName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return Manifest{}, false, err
		}
		defer rc.Close()
		var m Manifest
		if err := json.NewDecoder(rc).Decode(&m); err != nil {
			return m, false, fmt.Errorf("%s: %w", ManifestName, err)
		}
		return m, true, nil
	}
	return Manifest{}, false, nil
}

// Fs is a filesystem with the chapters inside volume files.
type Fs struct {
	afero.Fs
	mu     sync.Mutex
	layout map[string]*layout
}

// New is fsys with the chapters inside its volume files.
func New(fsys afero.Fs) *Fs { return &Fs{Fs: fsys, layout: map[string]*layout{}} }

// maxLayouts bounds the packed chapters whose layout is remembered.
const maxLayouts = 4096

// layout is where a packed chapter's bytes are: its own (headers) and the volume file's.
type layout struct {
	// of the volume file, to tell another one
	fileSize int64
	modTime  time.Time
	size     int64
	parts    []part
}

type part struct {
	at   int64
	size int64
	// data is the bytes, or nil for the volume file's at offset
	data   []byte
	offset int64
}

func (f *Fs) packed(name string) (file string, l *layout, err error) {
	file, inner, ok := Split(name)
	if !ok {
		return "", nil, nil
	}
	info, err := f.Fs.Stat(file)
	if err != nil || info.IsDir() {
		// a folder named like an archive: not ours
		if err != nil {
			return "", nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
		return "", nil, nil
	}
	f.mu.Lock()
	l = f.layout[name]
	f.mu.Unlock()
	if l != nil && l.fileSize == info.Size() && l.modTime.Equal(info.ModTime()) {
		return file, l, nil
	}
	h, err := f.Fs.Open(file)
	if err != nil {
		return "", nil, err
	}
	defer h.Close()
	r, err := zip.NewReader(h, info.Size())
	if err != nil {
		return "", nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	l, err = layoutOf(r, inner)
	if err != nil {
		return "", nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	l.fileSize, l.modTime = info.Size(), info.ModTime()
	f.mu.Lock()
	if len(f.layout) >= maxLayouts {
		clear(f.layout)
	}
	f.layout[name] = l
	f.mu.Unlock()
	return file, l, nil
}

// layoutOf lays the chapter out as a CBZ: its pages as the volume file has them (copied raw,
// so their bytes are the volume file's) and its ComicInfo.xml.
func layoutOf(r *zip.Reader, inner string) (*layout, error) {
	m, ok, err := ReadManifest(r)
	if err != nil {
		return nil, err
	}
	i := -1
	for j, c := range m.Chapters {
		if c.Name() == inner {
			i = j
		}
	}
	if !ok || i < 0 {
		return nil, fs.ErrNotExist
	}
	c := m.Chapters[i]
	w := &recorder{}
	zw := zip.NewWriter(w)
	for _, e := range r.File {
		if e.FileInfo().IsDir() || !strings.HasPrefix(e.Name, c.Dir+"/") {
			continue
		}
		offset, err := e.DataOffset()
		if err != nil {
			return nil, err
		}
		h := e.FileHeader
		h.Name = path.Base(e.Name)
		// the sizes are in the header, so none follow the data
		h.Flags &^= 0x8
		out, err := zw.CreateRaw(&h)
		if err != nil {
			return nil, err
		}
		if err := zw.Flush(); err != nil {
			return nil, err
		}
		w.from = &offset
		if _, err := io.CopyN(out, zeros{}, int64(e.CompressedSize64)); err != nil {
			return nil, err
		}
		if err := zw.Flush(); err != nil {
			return nil, err
		}
		w.from = nil
	}
	if c.ComicInfo != "" {
		out, err := zw.Create("ComicInfo.xml")
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(out, c.ComicInfo); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return &layout{size: w.n, parts: w.parts}, nil
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

// recorder keeps what's written, but the pages' bytes (from set): only where they are.
type recorder struct {
	parts []part
	n     int64
	from  *int64
}

func (r *recorder) Write(p []byte) (int, error) {
	n := int64(len(p))
	last := len(r.parts) - 1
	if r.from != nil {
		if last >= 0 && r.parts[last].data == nil && r.parts[last].offset+r.parts[last].size == *r.from {
			r.parts[last].size += n
		} else {
			r.parts = append(r.parts, part{at: r.n, size: n, offset: *r.from})
		}
		*r.from += n
	} else if last >= 0 && r.parts[last].data != nil {
		r.parts[last].data = append(r.parts[last].data, p...)
		r.parts[last].size += n
	} else {
		r.parts = append(r.parts, part{at: r.n, size: n, data: bytes.Clone(p)})
	}
	r.n += n
	return len(p), nil
}

// Open opens a file, or a packed chapter.
func (f *Fs) Open(name string) (afero.File, error) {
	file, l, err := f.packed(name)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return f.Fs.Open(name)
	}
	h, err := f.Fs.Open(file)
	if err != nil {
		return nil, err
	}
	r := &reader{file: h, parts: l.parts}
	return &chapterFile{SectionReader: io.NewSectionReader(r, 0, l.size), file: h, info: info{name: filepath.Base(name), l: l}}, nil
}

// Stat is a file's, or a packed chapter's: its size as a CBZ, the volume file's time.
func (f *Fs) Stat(name string) (os.FileInfo, error) {
	_, l, err := f.packed(name)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return f.Fs.Stat(name)
	}
	return info{name: filepath.Base(name), l: l}, nil
}

// OpenFile opens a file; a packed chapter only to read it.
func (f *Fs) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if f.isPacked(name) {
		if flag != os.O_RDONLY {
			return nil, &fs.PathError{Op: "open", Path: name, Err: ErrPacked}
		}
		return f.Open(name)
	}
	return f.Fs.OpenFile(name, flag, perm)
}

// Rename moves a file, never a packed chapter.
func (f *Fs) Rename(from, to string) error {
	if f.isPacked(from) || f.isPacked(to) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: ErrPacked}
	}
	return f.Fs.Rename(from, to)
}

// Remove removes a file, never a packed chapter.
func (f *Fs) Remove(name string) error {
	if f.isPacked(name) {
		return &fs.PathError{Op: "remove", Path: name, Err: ErrPacked}
	}
	return f.Fs.Remove(name)
}

func (f *Fs) isPacked(name string) bool {
	_, l, err := f.packed(name)
	return err == nil && l != nil
}

type reader struct {
	file  io.ReaderAt
	parts []part
}

func (r *reader) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for _, pt := range r.parts {
		if n == len(p) {
			break
		}
		if off >= pt.at+pt.size || off < pt.at {
			continue
		}
		in := off - pt.at
		want := min(int64(len(p)-n), pt.size-in)
		if pt.data != nil {
			copy(p[n:], pt.data[in:in+want])
		} else if got, err := r.file.ReadAt(p[n:n+int(want)], pt.offset+in); int64(got) < want {
			if err == nil || err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return n + got, err
		}
		n += int(want)
		off += want
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

type info struct {
	name string
	l    *layout
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.l.size }
func (i info) Mode() os.FileMode  { return 0o444 }
func (i info) ModTime() time.Time { return i.l.modTime }
func (i info) IsDir() bool        { return false }
func (i info) Sys() any           { return nil }

// chapterFile is a packed chapter opened: only read.
type chapterFile struct {
	*io.SectionReader
	file afero.File
	info info
}

func (c *chapterFile) Close() error               { return c.file.Close() }
func (c *chapterFile) Name() string               { return c.info.name }
func (c *chapterFile) Stat() (os.FileInfo, error) { return c.info, nil }
func (c *chapterFile) Sync() error                { return nil }

func (c *chapterFile) Readdir(int) ([]os.FileInfo, error) { return nil, c.denied("readdir") }
func (c *chapterFile) Readdirnames(int) ([]string, error) { return nil, c.denied("readdir") }
func (c *chapterFile) Truncate(int64) error               { return c.denied("truncate") }
func (c *chapterFile) Write([]byte) (int, error)          { return 0, c.denied("write") }
func (c *chapterFile) WriteAt([]byte, int64) (int, error) { return 0, c.denied("write") }
func (c *chapterFile) WriteString(string) (int, error)    { return 0, c.denied("write") }

func (c *chapterFile) denied(op string) error {
	return &fs.PathError{Op: op, Path: c.info.name, Err: ErrPacked}
}

// the links of the filesystem below, which has them if it's the system's

// LstatIfPossible is afero.Lstater's.
func (f *Fs) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	if l, ok := f.Fs.(afero.Lstater); ok && !f.isPacked(name) {
		return l.LstatIfPossible(name)
	}
	info, err := f.Stat(name)
	return info, false, err
}

// SymlinkIfPossible is afero.Linker's.
func (f *Fs) SymlinkIfPossible(old, name string) error {
	if l, ok := f.Fs.(afero.Linker); ok {
		return l.SymlinkIfPossible(old, name)
	}
	return &os.LinkError{Op: "symlink", Old: old, New: name, Err: afero.ErrNoSymlink}
}

// ReadlinkIfPossible is afero.LinkReader's.
func (f *Fs) ReadlinkIfPossible(name string) (string, error) {
	if l, ok := f.Fs.(afero.LinkReader); ok {
		return l.ReadlinkIfPossible(name)
	}
	return "", &fs.PathError{Op: "readlink", Path: name, Err: afero.ErrNoReadlink}
}
