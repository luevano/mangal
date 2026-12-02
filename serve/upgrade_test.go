package serve

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/web/apiv1"
	"github.com/spf13/afero"
)

// TestV1Upgrade: the summary by kind and manga, a manga's ranges and chapters, the export,
// then the apply (undoable) leaves nothing to do.
func TestV1Upgrade(t *testing.T) {
	s, _, _ := newHealthServer(t)
	c, err := s.api.services(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 2, 4} {
		if err := afero.WriteFile(c.Env().FS, fmt.Sprintf("/lib/One-Punch Man/%d.cbz", n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var summary library.UpgradePlan
	if code := s.call(t, "GET", "/api/v1/library/upgrade", "", &summary); code != http.StatusOK || len(summary.Kinds) == 0 || len(summary.Mangas) != 1 ||
		summary.Mangas[0].Chapters != nil || summary.Mangas[0].Kinds[0].Ranges != "1-2, 4" {
		t.Fatalf("summary %d %+v", code, summary)
	}
	var export library.UpgradePlan
	if code := s.call(t, "GET", "/api/v1/library/upgrade?chapters=true", "", &export); code != http.StatusOK || len(export.Mangas[0].Chapters) != 3 {
		t.Fatalf("export %d %+v", code, export)
	}
	var manga library.UpgradePlan
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/upgrade", "", &manga); code != http.StatusOK || len(manga.Mangas[0].Chapters) != 3 ||
		manga.Mangas[0].Chapters[0].Changes[0].Field == "" {
		t.Fatalf("manga %d %+v", code, manga)
	}
	var e apiv1.Error
	if code := s.call(t, "GET", "/api/v1/library/mangas/99/upgrade", "", &e); code != http.StatusNotFound {
		t.Errorf("unknown manga: %d", code)
	}

	var plan apiv1.ChangeResponse
	if code := s.call(t, "POST", "/api/v1/library/upgrade", `{"manga":1}`, &plan); code != http.StatusOK || plan.Plan == nil || plan.Plan.Kind != core.KindUpgrade || plan.Plan.Nothing {
		t.Fatalf("plan %d %+v", code, plan)
	}
	var applied apiv1.ChangeResponse
	body := fmt.Sprintf(`{"manga":1,"expect":%q}`, plan.Plan.Hash)
	if code := s.call(t, "POST", "/api/v1/library/upgrade?apply=1", body, &applied); code != http.StatusOK || !applied.Applied || applied.Result.OpID == 0 || applied.Undo == nil {
		t.Fatalf("apply %d %+v", code, applied)
	}
	if code := s.call(t, "GET", "/api/v1/library/upgrade", "", &summary); code != http.StatusOK || summary.UpToDate != 1 {
		t.Errorf("after %d %+v", code, summary)
	}
}

// TestV1IDs: the chapters to look up per provider (filtered), the plan, and its apply (a
// provider not installed is skipped, said in the result's lines).
func TestV1IDs(t *testing.T) {
	s, _, _ := newHealthServer(t)
	c, err := s.api.services(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Env().Storage.Library().DB.Exec(`UPDATE downloads SET provider = 'q', manga_id = '', chapter_url = 'https://q/c/' || chapter`); err != nil {
		t.Fatal(err)
	}
	var ids library.IDLookupPlan
	if code := s.call(t, "GET", "/api/v1/library/ids", "", &ids); code != http.StatusOK || ids.Chapters == 0 || len(ids.Providers) != 1 ||
		ids.Providers[0].Provider != "q" || ids.Providers[0].Items != nil {
		t.Fatalf("ids %d %+v", code, ids)
	}
	if code := s.call(t, "GET", "/api/v1/library/ids?provider=other", "", &ids); code != http.StatusOK || ids.Chapters != 0 {
		t.Fatalf("other provider %d %+v", code, ids)
	}

	var plan apiv1.ChangeResponse
	if code := s.call(t, "POST", "/api/v1/library/ids", `{"providers":["q"]}`, &plan); code != http.StatusOK || plan.Plan == nil || plan.Plan.Kind != core.KindIDLookup || plan.Plan.Nothing {
		t.Fatalf("plan %d %+v", code, plan)
	}
	var applied apiv1.ChangeResponse
	body := fmt.Sprintf(`{"providers":["q"],"expect":%q}`, plan.Plan.Hash)
	if code := s.call(t, "POST", "/api/v1/library/ids?apply=1", body, &applied); code != http.StatusOK || !applied.Applied || applied.Result == nil ||
		len(applied.Result.Lines) != 1 || !applied.Result.Lines[0].Warn {
		t.Fatalf("apply %d %+v", code, applied)
	}
}
