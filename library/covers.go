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

// CoversDir is the folder of a manga folder that keeps every cover it had (MANGA-124); its
// cover.jpg is a copy of one of them.
const CoversDir = ".covers"

// coverDistance is the dHash distance (of 64 bits) up to which two covers are the same art:
// a re-encode or a resize stays within a few bits, another volume's art is far past it.
const coverDistance = 8

// CoverImage is what a cover's bytes are.
type CoverImage struct {
	// Hash is the sha256 of the bytes, PHash their dHash ("" when they can't be decoded,
	// Width and Height are 0 then).
	Hash, PHash   string
	Size          int64
	Width, Height int
}

// ReadCoverImage hashes a cover. Bytes that aren't an image are an error; an image Go can't
// decode (AVIF) only has no PHash.
func ReadCoverImage(data []byte) (CoverImage, error) {
	if ct := http.DetectContentType(data); !strings.HasPrefix(ct, "image/") {
		return CoverImage{}, fmt.Errorf("not an image (%s)", ct)
	}
	sum := sha256.Sum256(data)
	c := CoverImage{Hash: hex.EncodeToString(sum[:]), Size: int64(len(data))}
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

// CoverName is a cover's file name in CoversDir: "<source>-<hash's first 12>.jpg", the
// extension cover.jpg has whatever the format.
func CoverName(source, hash string) string {
	return source + "-" + hash[:min(12, len(hash))] + filepath.Ext(metadata.FilenameCoverJPG)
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

// SetCover makes data the manga folder's cover.jpg: the old one goes to the trash, never
// overwritten, the moves recorded in f.Journal (an undo puts it back).
func (f Files) SetCover(ctx context.Context, mangaDir string, data []byte) error {
	path := filepath.Join(mangaDir, metadata.FilenameCoverJPG)
	m := &mover{ctx: ctx, files: f}
	write := func(staged string) error { return afero.WriteFile(f.FS, staged, data, f.Modes.File) }
	if err := f.replaceFile(newTrashBatch(), "covers", path, path, write, m.move); err != nil {
		return m.fail(err)
	}
	return nil
}
