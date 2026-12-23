package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/ajdnik/imghash/v2"
	"github.com/ajdnik/imghash/v2/hashtype"
	"github.com/ajdnik/imghash/v2/similarity"
	"github.com/luevano/libmangal/metadata"
	"github.com/spf13/afero"
	_ "golang.org/x/image/webp"
)

// CoversDir is the folder of a manga folder that keeps every cover it had but the active
// one (MANGA-124): that one is the folder's cover file (CoverFiles), moved out of CoversDir
// and back, never copied.
const CoversDir = ".covers"

// CoverFiles are the names a manga folder's cover file has, the one a download writes
// first.
var CoverFiles = []string{metadata.FilenameCoverJPG, "cover.jpeg", "cover.png", "cover.webp", "cover.gif", "cover.avif"}

// FindCovers are the cover files (CoverFiles) the manga folder has, in that order: one,
// unless a download wrote a cover.jpg next to another.
func FindCovers(fsys afero.Fs, mangaDir string) ([]string, error) {
	var found []string
	for _, name := range CoverFiles {
		exists, err := afero.Exists(fsys, filepath.Join(mangaDir, name))
		if err != nil {
			return nil, err
		}
		if exists {
			found = append(found, name)
		}
	}
	return found, nil
}

// coverDistance is the dHash distance (of 64 bits) up to which two covers are the same art:
// a re-encode or a resize stays within a few bits, another volume's art is far past it.
const coverDistance = 8

// CoverImage is what a cover's bytes are.
type CoverImage struct {
	// Hash is the sha256 of the bytes, PHash their dHash ("" when they can't be decoded,
	// Width and Height are 0 then).
	Hash, PHash string
	Size        int64
	// Ext is the extension of its format (".png"), ".jpg" for an image of another one.
	Ext           string
	Width, Height int
}

// ReadCoverImage hashes a cover. Bytes that aren't an image are an error; an image Go can't
// decode (AVIF) only has no PHash.
func ReadCoverImage(data []byte) (CoverImage, error) {
	ct := http.DetectContentType(data)
	if !strings.HasPrefix(ct, "image/") {
		return CoverImage{}, fmt.Errorf("not an image (%s)", ct)
	}
	sum := sha256.Sum256(data)
	c := CoverImage{Hash: hex.EncodeToString(sum[:]), Size: int64(len(data)), Ext: ".jpg"}
	if ext, ok := coverExts[ct]; ok {
		c.Ext = ext
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return c, nil
	}
	b := img.Bounds()
	c.Width, c.Height = b.Dx(), b.Dy()
	dh, err := imghash.NewDifference()
	if err != nil {
		return c, err
	}
	if h, err := dh.Calculate(img); err == nil {
		if b, ok := h.(hashtype.Binary); ok {
			c.PHash = hex.EncodeToString(b)
		}
	}
	return c, nil
}

// SameCover is true when two perceptual hashes (CoverImage.PHash) are the same art.
func SameCover(a, b string) bool {
	x, errA := hex.DecodeString(a)
	y, errB := hex.DecodeString(b)
	if errA != nil || errB != nil || len(x) == 0 || len(x) != len(y) {
		return false
	}
	d, err := similarity.Hamming(hashtype.Binary(x), hashtype.Binary(y))
	return err == nil && d <= coverDistance
}

var coverExts = map[string]string{"image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/avif": ".avif"}

// CoverName is a cover's file name in CoversDir: "<source>-<hash's first 12><ext>", ext
// its format's (CoverImage.Ext).
func CoverName(source, hash, ext string) string {
	return source + "-" + hash[:min(12, len(hash))] + ext
}

// CoverSource is the source of a CoversDir file name (CoverName), "" for another name.
func CoverSource(name string) string {
	i := strings.LastIndexByte(name, '-')
	if i <= 0 || strings.HasPrefix(name, ".") {
		return ""
	}
	return name[:i]
}

// AddCover writes a cover into the manga folder's CoversDir as name, never over a file
// there (fs.ErrExist). Adding a cover changes nothing a reader sees: it isn't recorded in
// the journal.
func (f Files) AddCover(mangaDir, name string, data []byte) error {
	dir := filepath.Join(mangaDir, CoversDir)
	to := filepath.Join(dir, name)
	if exists, err := afero.Exists(f.FS, to); err != nil {
		return err
	} else if exists {
		return fmt.Errorf("add cover %s: %w", to, fs.ErrExist)
	}
	if err := f.FS.MkdirAll(dir, f.Modes.Dir); err != nil {
		return fmt.Errorf("add cover: %w", err)
	}
	part := filepath.Join(dir, "."+name+".part")
	if err := afero.WriteFile(f.FS, part, data, f.Modes.File); err != nil {
		return fmt.Errorf("add cover: %w", errors.Join(err, removeIfExists(f.FS, part)))
	}
	if err := f.FS.Rename(part, to); err != nil {
		_ = f.FS.Remove(part)
		return fmt.Errorf("add cover: %w", err)
	}
	return nil
}

// SetCover makes the cover in CoversDir (its name) the manga folder's cover file,
// "cover" and its extension: the cover file it has (cur, a CoverFiles name, "" for none)
// moves into CoversDir as keep. Moves only, recorded in f.Journal: an undo moves them back.
func (f Files) SetCover(ctx context.Context, mangaDir, cur, keep, cover string) error {
	dir := filepath.Join(mangaDir, CoversDir)
	m := &mover{ctx: ctx, files: f}
	if cur != "" {
		if err := m.move(filepath.Join(mangaDir, cur), filepath.Join(dir, keep)); err != nil {
			return m.fail(err)
		}
	}
	if err := m.move(filepath.Join(dir, cover), filepath.Join(mangaDir, "cover"+filepath.Ext(cover))); err != nil {
		return m.fail(err)
	}
	return nil
}

// DeleteCovers moves the covers of the manga folder's CoversDir (their names) to the trash,
// recorded in f.Journal: an undo moves them back.
func (f Files) DeleteCovers(ctx context.Context, mangaDir string, names []string) error {
	batch := newTrashBatch()
	for _, name := range names {
		if err := f.trashIfExists(ctx, batch, filepath.Join(mangaDir, CoversDir, name)); err != nil {
			return err
		}
	}
	return nil
}
