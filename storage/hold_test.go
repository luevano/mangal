package storage

import (
	"errors"
	"testing"
	"time"
)

func TestHold(t *testing.T) {
	data := openData(t)
	library, watches := Library{DB: data}, Watches{DB: data}
	for _, dir := range []string{"Berserk", "Berserk 2"} {
		if err := library.RecordDownload("/lib", dir, Download{Path: "/lib/" + dir + "/1.cbz", Provider: "p", MangaID: dir, MangaTitle: dir, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	keep, _, _ := library.MangaByFolder("/lib", "Berserk")
	other, _, _ := library.MangaByFolder("/lib", "Berserk 2")

	if err := library.SetHold([]int64{keep.ID}, "paused"); err == nil {
		t.Error("set an unknown mark")
	}
	if err := library.SetHold([]int64{999}, HoldHiatus); !errors.Is(err, ErrMangaNotFound) {
		t.Errorf("set on a missing manga: %v", err)
	}
	if err := library.SetHold([]int64{other.ID}, HoldEnded); err != nil {
		t.Fatal(err)
	}
	if err := library.SetNewProvider(other.ID, "gone from p"); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := library.MangaByID(other.ID); m.Hold != HoldEnded || m.NewProvider != "gone from p" {
		t.Errorf("manga %+v", m)
	}
	// the kept manga gets the marks it hasn't got
	if err := library.Merge(keep.ID, other.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := library.MangaByID(keep.ID); m.Hold != HoldEnded || m.NewProvider != "gone from p" {
		t.Errorf("merged %+v", m)
	}
	// a move to another provider clears the need of one
	if err := library.Move(MangaMove{Manga: keep.ID, Source: Source{Provider: "q", MangaID: "b", Title: "Berserk"}, From: "/lib/Berserk", To: "/lib/Berserk", At: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := library.MangaByID(keep.ID); m.Hold != HoldEnded || m.NewProvider != "" {
		t.Errorf("moved %+v", m)
	}

	w, err := watches.Add(Watch{Provider: "p", MangaID: "x", Title: "X", Hold: HoldHiatus, NeedsRelink: true, RelinkKind: RelinkProvider, RelinkReason: "has 60-63"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := watches.Get(w.ID)
	if got.Hold != HoldHiatus || got.RelinkKind != RelinkProvider || got.RelinkLabel() != "needs a new provider" {
		t.Errorf("added %+v", got)
	}
	// a check keeps the hold and the re-link kind, and writes the coverage
	got.Coverage, got.Hold = "has 1 of 20", ""
	if err := watches.SaveCheck(got); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w.ID); got.Hold != HoldHiatus || got.Coverage != "has 1 of 20" || got.RelinkKind != RelinkProvider {
		t.Errorf("after a check %+v", got)
	}
	if err := watches.Relink(w.ID, "q", "x", "X", 0, time.Unix(2, 0)); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w.ID); got.NeedsRelink || got.RelinkKind != "" || got.Coverage != "" || got.RelinkLabel() != "" {
		t.Errorf("re-linked %+v", got)
	}
	// the kind goes with the flag
	got.NeedsRelink, got.RelinkKind = false, RelinkProvider
	if err := watches.Save(got); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w.ID); got.RelinkKind != "" {
		t.Errorf("kind without the flag %+v", got)
	}
}

// TestHoldJoin: a watch's own hold folds into the library manga it joins when the manga
// has none or the same, a different one stays on both; a forgotten manga leaves its hold
// to its watches without one; the migration folds the existing the same way.
func TestHoldJoin(t *testing.T) {
	data := openData(t)
	library, watches := Library{DB: data}, Watches{DB: data}
	w, err := watches.Add(Watch{Provider: "p", MangaID: "b", Title: "Berserk", Hold: HoldEnded})
	if err != nil {
		t.Fatal(err)
	}
	if err := library.RecordDownload("/lib", "Berserk", Download{Path: "/lib/Berserk/1.cbz", Provider: "p", MangaID: "b", MangaTitle: "Berserk", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := library.MangaByFolder("/lib", "Berserk")
	got, _ := watches.Get(w.ID)
	if got.LibraryManga != m.ID || got.Hold != "" {
		t.Errorf("joined %+v", got)
	}
	if m, _, _ = library.MangaByID(m.ID); m.Hold != HoldEnded {
		t.Errorf("manga %+v", m)
	}
	// forgotten, the watch keeps the hold
	if err := library.RemoveMangas(m.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w.ID); got.LibraryManga != 0 || got.Hold != HoldEnded {
		t.Errorf("left %+v", got)
	}

	// joining a manga with another hold: both stay
	if err := library.RecordDownload("/lib", "Guts", Download{Path: "/lib/Guts/1.cbz", Provider: "q", MangaID: "g", MangaTitle: "Guts", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	g, _, _ := library.MangaByFolder("/lib", "Guts")
	if err := library.SetHold([]int64{g.ID}, HoldHiatus); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(`UPDATE watches SET library_manga = ? WHERE id = ?`, g.ID, w.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w.ID); got.Hold != HoldEnded {
		t.Errorf("conflict, watch %+v", got)
	}
	if g, _, _ = library.MangaByID(g.ID); g.Hold != HoldHiatus || !HoldConflict(g.Hold, got.Hold) || FoldHold(g.Hold, got.Hold) != HoldHiatus {
		t.Errorf("conflict, manga %+v", g)
	}
	// forgotten, the watch keeps its own
	if err := library.RemoveMangas(g.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w.ID); got.Hold != HoldEnded {
		t.Errorf("left with its own %+v", got)
	}

	// what's stored twice before the migration: the same hold folds, another stays
	w2, err := watches.Add(Watch{Provider: "p", MangaID: "c", Title: "Claymore"})
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"Same", "Other"} {
		if err := library.RecordDownload("/lib", dir, Download{Path: "/lib/" + dir + "/1.cbz", Provider: "r", MangaID: dir, MangaTitle: dir, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	same, _, _ := library.MangaByFolder("/lib", "Same")
	other, _, _ := library.MangaByFolder("/lib", "Other")
	if err := library.SetHold([]int64{same.ID, other.ID}, HoldHiatus); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(`DROP TRIGGER hold_join; DROP TRIGGER hold_join_insert; DROP TRIGGER hold_leave`); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(`UPDATE watches SET library_manga = ?, hold = 'hiatus' WHERE id = ?`, same.ID, w2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(`UPDATE watches SET library_manga = ?, hold = 'ended' WHERE id = ?`, other.ID, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := data.Exec(holdJoin); err != nil {
		t.Fatal(err)
	}
	if got, _ = watches.Get(w2.ID); got.Hold != "" {
		t.Errorf("migrated the same %+v", got)
	}
	if got, _ = watches.Get(w.ID); got.Hold != HoldEnded {
		t.Errorf("migrated another %+v", got)
	}
	if other, _, _ = library.MangaByID(other.ID); other.Hold != HoldHiatus {
		t.Errorf("migrated manga %+v", other)
	}
	if FoldHold(HoldHiatus, "") != HoldHiatus || FoldHold("", HoldHiatus) != HoldHiatus || FoldHold(HoldHiatus, HoldEnded) != HoldHiatus || FoldHold("", "") != "" {
		t.Error("FoldHold")
	}
	if HoldConflict(HoldHiatus, HoldHiatus) || HoldConflict("", HoldEnded) || HoldConflict(HoldEnded, "") {
		t.Error("HoldConflict")
	}
}
