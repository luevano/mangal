package apiconv

import (
	"testing"

	"github.com/luevano/mangal/v5/storage"
)

func TestLibraryDownloadUnlinked(t *testing.T) {
	for _, tt := range []struct {
		name, id, oldSite, note string
		want                    bool
	}{
		{name: "no id", want: true},
		{name: "its id", id: "m"},
		{name: "the old site's id", id: "Zombie-100", oldSite: "MangaSee", want: true},
		{name: "linked after", id: "m", oldSite: "MangaSee", note: storage.OriginSet},
	} {
		d := LibraryDownload(storage.Download{Provider: "p", MangaID: tt.id, OriginNote: tt.note}, tt.oldSite)
		if got := d.Unlinked != nil; got != tt.want {
			t.Errorf("%s: unlinked %v", tt.name, got)
		}
	}
}
