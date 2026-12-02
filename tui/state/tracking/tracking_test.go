package tracking

import (
	"context"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
)

func TestForm(t *testing.T) {
	key := storage.TrackKey{Manga: 3}
	tracks := []core.Track{
		{Tracker: "anilist", Name: "AniList", LibraryManga: 3, Enabled: true, Account: "david", ID: "30002", Tracked: true, Started: "2026-01-02", Progress: 10, Suggestion: 12,
			Pending: true, Remote: &core.TrackerEntry{Found: true, Progress: 14, Started: "2025-12-01", Status: "CURRENT"}},
		{Tracker: "kitsu", Name: "Kitsu", LibraryManga: 3, Enabled: true, ID: "7", Suggestion: 12},
		{Tracker: "myanimelist", Name: "MyAnimeList", LibraryManga: 3, Suggestion: 12},
	}
	s := newState(key, "Berserk", tracks)
	if bad := base.KeyInconsistencies(s.KeyMap()); len(bad) != 0 {
		t.Errorf("form keys: %v", bad)
	}
	if s.read[0].Value() != "10" || s.read[1].Value() != "12" || s.started[0].Value() != "2026-01-02" {
		t.Errorf("prefilled %q %q %q", s.read[0].Value(), s.read[1].Value(), s.started[0].Value())
	}
	if h := hint(tracks[0]); !strings.Contains(h, "pending") || !strings.Contains(h, "there: 14 read since 2025-12-01 (current)") {
		t.Errorf("hint %q", h)
	}
	if !strings.Contains(hint(tracks[2]), "link it first") || !strings.Contains(hint(tracks[1]), "not logged in") {
		t.Errorf("hints %q, %q", hint(tracks[2]), hint(tracks[1]))
	}
	if h := hint(core.Track{Tracker: "kitsu", Name: "Kitsu"}); !strings.Contains(h, "bind it first") {
		t.Errorf("outside the library %q", h)
	}
	if c := s.changes(); len(c) != 0 || s.send.On() {
		t.Errorf("unchanged: %+v", c)
	}

	// Kitsu on as shown: its suggestion syncs as a read; AniList's chapters set exactly
	s = newState(key, "Berserk", tracks)
	s.on[1].SetOn(true)
	s.read[0].SetValue("4")
	c := s.changes()
	if len(c) != 2 || c[0].tracker != "anilist" || c[0].req.Progress == nil || *c[0].req.Progress != 4 || c[0].req.Started != nil ||
		c[1].tracker != "kitsu" || c[1].off || c[1].req.Progress != nil || c[1].req.Started != nil {
		t.Errorf("changes %+v", c)
	}
	// AniList off
	s = newState(key, "Berserk", tracks)
	s.on[0].SetOn(false)
	if c := s.changes(); len(c) != 1 || !c[0].off {
		t.Errorf("off %+v", c)
	}

	// MyAnimeList (no id) with an id picked: on, sent as the user's; the manga's id picked
	// on AniList follows the manga (no own id), nothing to change
	s = newState(key, "Berserk", tracks)
	s.Update(context.Background(), idPickedMsg{i: 2, id: "55"})
	s.Update(context.Background(), idPickedMsg{i: 0, id: "30002"})
	if c := s.changes(); len(c) != 1 || c[0].tracker != "myanimelist" || c[0].req.ID == nil || *c[0].req.ID != "55" || !strings.Contains(s.View(), "55 (yours)") {
		t.Errorf("own id %+v", c)
	}

	if line := Line(tracks, "alt+k"); line != "tracking: AniList 10 since 2026-01-02 (pending) (alt+k)" {
		t.Errorf("header %q", line)
	}
	if line := Line(tracks[1:], "alt+k"); !strings.Contains(line, "none") {
		t.Errorf("header %q", line)
	}
}

// a tracker ahead of the read history offers marking the chapters up to it read
func TestMarkAhead(t *testing.T) {
	key := storage.TrackKey{Manga: 3}
	tracks := []core.Track{
		{Tracker: "anilist", Name: "AniList", Suggestion: 12, Remote: &core.TrackerEntry{Found: true, Progress: 14}},
		{Tracker: "kitsu", Name: "Kitsu", Suggestion: 12, Remote: &core.TrackerEntry{Found: true, Progress: 20}},
	}
	s := newState(key, "Berserk", tracks)
	if s.markAhead == nil || s.ahead != 20 || !strings.Contains(s.View(), "Mark 1–20 read") {
		t.Errorf("mark ahead %d:\n%s", s.ahead, s.View())
	}
	tracks[1].Remote.Progress = 5
	tracks[0].Remote = nil
	if s := newState(key, "Berserk", tracks); s.markAhead != nil {
		t.Error("none ahead, offered")
	}
}
