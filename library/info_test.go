package library

import (
	"archive/zip"
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// TestReadInfo: the description from the series.json (html kept), the genres and
// tags from the newest chapter's ComicInfo.xml
func TestReadInfo(t *testing.T) {
	fsys := afero.NewMemMapFs()
	_ = afero.WriteFile(fsys, "/m/series.json", []byte(`{"metadata":{"description_text":"One.<br><br>Two &amp; three.","year":2001,"publication_run":"May 2001 - October 2014"}}`), 0o644)
	cbz := func(genre, tags string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("ComicInfo.xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><ComicInfo><Summary>ignored</Summary><Genre>` + genre + `</Genre><Tags>` + tags + `</Tags></ComicInfo>`))
		_ = zw.Close()
		return buf.Bytes()
	}
	_ = afero.WriteFile(fsys, "/m/1.cbz", cbz("Old", ""), 0o644)
	_ = afero.WriteFile(fsys, "/m/2.cbz", cbz("Action, Horror", "Demons,Gore,Demons"), 0o644)
	now := time.Now()
	info := ReadInfo(fsys, "/m", []storage.Download{
		{Path: "/m/2.cbz", Format: "CBZ", Downloaded: now},
		{Path: "/m/1.cbz", Format: "CBZ", Downloaded: now.Add(-time.Hour)},
		{Path: "/m/3.pdf", Format: "PDF", Downloaded: now.Add(time.Hour)},
	})
	if info.Description != "One.<br><br>Two &amp; three." || info.Year != 2001 || info.PublicationRun != "May 2001 - October 2014" {
		t.Errorf("series.json: %+v", info)
	}
	if !slices.Equal(info.Genres, []string{"Action", "Horror"}) || !slices.Equal(info.Tags, []string{"Demons", "Gore"}) {
		t.Errorf("genres %q, tags %q", info.Genres, info.Tags)
	}
	if got := ReadInfo(fsys, "/none", nil); got.Description != "" || got.Genres != nil {
		t.Errorf("nothing to read: %+v", got)
	}
}
