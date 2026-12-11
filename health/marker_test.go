package health

import (
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

// a marker lacking or having other metadata ids than the library is M3's, fixed by marking
func TestStaleMarker(t *testing.T) {
	m := storage.Manga{ID: 7, Title: "Berserk", Parent: "/dl", Dir: "Berserk", Sources: []storage.Source{{Provider: "p", MangaID: "b", Current: true}}}
	s := &snapshot{mangas: []storage.Manga{m}, fs: &fsData{markers: map[int64]*libmangal.MangaDirInfo{}},
		bindings: map[[2]string][]storage.Binding{{"p", "b"}: {{Provider: "p", MangaID: "b", Source: metadata.IDCodeKitsu, ID: "5"}}}}
	marker := &libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "b"}}
	s.fs.markers[m.ID] = marker
	out := markerFindings(s)
	if len(out) != 1 || out[0].Part != "marker-ids" || out[0].Fix.Action == nil || out[0].Fix.Action.Kind != ActionMark || out[0].Fix.Action.Manga != m.ID {
		t.Fatalf("findings %+v", out)
	}
	marker.MetadataIDs = []metadata.ID{{Raw: "5", Source: metadata.IDSourceKitsu, Code: metadata.IDCodeKitsu}}
	if out := markerFindings(s); len(out) != 0 {
		t.Errorf("agreeing marker: %+v", out)
	}
}
