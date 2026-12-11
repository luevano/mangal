package serve

import (
	"context"
	"net/http"
	"testing"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/template"
)

// TestV1RenamePreview: the reference lists the template's data, a broken template answers
// its problem, a good one every folder.
func TestV1RenamePreview(t *testing.T) {
	s, _, _ := newHealthServer(t)
	c, err := s.api.services(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Env().FS.MkdirAll("/lib/Loose", 0o755); err != nil {
		t.Fatal(err)
	}
	var refs []template.Ref
	if code := s.call(t, "GET", "/api/v1/library/rename/reference", "", &refs); code != http.StatusOK || len(refs) < 40 || refs[0].Expr != ".Name" || refs[0].Example == "" {
		t.Fatalf("reference %d %+v", code, refs)
	}
	var p core.RenamePreview
	if code := s.call(t, "POST", "/api/v1/library/rename/preview", `{"manga_template":"{{ .Name"}`, &p); code != http.StatusOK || p.MangaError == nil || p.MangaError.Line != 1 || len(p.Folders) != 0 {
		t.Fatalf("broken template %d %+v", code, p)
	}
	var ok core.RenamePreview
	var e ErrorResponse
	if code := s.call(t, "POST", "/api/v1/library/rename/preview", `{"fallback_template":"{{ .Manga.Title }} x"}`, &ok); code != http.StatusOK || ok.MangaError != nil || ok.FallbackError != nil || len(ok.Folders) != 1 || ok.Folders[0].Gaps[0].Kind != "no_marker" {
		s.call(t, "POST", "/api/v1/library/rename/preview", `{}`, &e)
		t.Fatalf("preview %d %+v %+v", code, ok, e)
	}
}
