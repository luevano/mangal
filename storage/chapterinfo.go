package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// chapterInfoTable: what a chapter file is made of (MANGA-102), read from it at download,
// repack, first view, while it's read or by a scan, and kept: the active version's by
// its download, another version's on its row.
const chapterInfoTable = `CREATE TABLE chapter_info (
	download TEXT PRIMARY KEY REFERENCES downloads (path) ON UPDATE CASCADE ON DELETE CASCADE,
	info     TEXT NOT NULL
);
ALTER TABLE chapter_versions ADD COLUMN info TEXT NOT NULL DEFAULT ''`

// ChapterInfo is what a chapter file is made of, from its pages' headers.
type ChapterInfo struct {
	// Size and MTime are the file's when it was read (a folder's: of its files): another
	// size or time and it's read again.
	Size  int64 `json:"size"`
	MTime int64 `json:"mtime"`
	Pages int   `json:"pages"`
	// ImageFormats are how many pages of each image format (jpeg, png, webp, ...; by the
	// name when the header can't be read: avif, jxl).
	ImageFormats map[string]int `json:"image_formats,omitempty"`
	// The pages' smallest and largest sides, and the most common size (0 when no page
	// header could be read).
	MinWidth  int `json:"min_width,omitempty"`
	MaxWidth  int `json:"max_width,omitempty"`
	MinHeight int `json:"min_height,omitempty"`
	MaxHeight int `json:"max_height,omitempty"`
	Width     int `json:"width,omitempty"`
	Height    int `json:"height,omitempty"`
	// Spreads are the pages wider than tall (double pages).
	Spreads int `json:"spreads,omitempty"`
	// ImageBytes is the pages' size, uncompressed.
	ImageBytes int64     `json:"image_bytes,omitempty"`
	Read       time.Time `json:"read"`
}

func marshalInfo(info *ChapterInfo) (string, error) {
	if info == nil {
		return "", nil
	}
	b, err := json.Marshal(info)
	return string(b), err
}

func unmarshalInfo(raw string) (*ChapterInfo, error) {
	if raw == "" {
		return nil, nil
	}
	var info ChapterInfo
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// ChapterInfo is the info of the download's file (path), ok false when none was read.
func (l Library) ChapterInfo(path string) (ChapterInfo, bool, error) {
	var raw string
	err := l.DB.QueryRow(`SELECT info FROM chapter_info WHERE download = ?`, path).Scan(&raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ChapterInfo{}, false, nil
	case err != nil:
		return ChapterInfo{}, false, fmt.Errorf("chapter info of %s: %w", path, err)
	}
	info, err := unmarshalInfo(raw)
	if err != nil || info == nil {
		return ChapterInfo{}, false, err
	}
	return *info, true, nil
}

// SetChapterInfo records the info of the download's file (path); a path that isn't a
// download is ignored.
func (l Library) SetChapterInfo(path string, info ChapterInfo) error {
	raw, err := marshalInfo(&info)
	if err != nil {
		return err
	}
	if _, err := l.DB.Exec(`INSERT INTO chapter_info (download, info) SELECT path, ? FROM downloads WHERE path = ?
ON CONFLICT (download) DO UPDATE SET info = excluded.info`, raw, path); err != nil {
		return fmt.Errorf("record chapter info of %s: %w", path, err)
	}
	return nil
}

// WithoutChapterInfo are the downloads of the library (manga 0: every one) whose file has
// no info recorded.
func (l Library) WithoutChapterInfo(manga int64) ([]Download, error) {
	where := `WHERE NOT EXISTS (SELECT 1 FROM chapter_info i WHERE i.download = d.path)`
	args := []any{}
	if manga != 0 {
		where += ` AND c.manga = ?`
		args = append(args, manga)
	}
	return queryDownloads(l.DB, where+` ORDER BY c.manga, c.number`, args...)
}
