package library

import (
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
)

func TestTrackingForm(t *testing.T) {
	manga := storage.Manga{ID: 3, Title: "Berserk"}
	if bad := base.KeyInconsistencies(newMangaState(manga).keyMap()); len(bad) != 0 {
		t.Errorf("manga keys: %v", bad)
	}
	tracks := []core.Track{
		{Tracker: "anilist", Name: "AniList", Enabled: true, Account: "david", ID: "30002", Tracked: true, Started: "2026-01-02", Progress: 10, Suggestion: 12},
		{Tracker: "kitsu", Name: "Kitsu", Enabled: true, ID: "7", Suggestion: 12},
		{Tracker: "myanimelist", Name: "MyAnimeList", Suggestion: 12},
	}
	s := newTrackingState(manga, tracks)
	if bad := base.KeyInconsistencies(s.KeyMap()); len(bad) != 0 {
		t.Errorf("form keys: %v", bad)
	}
	if s.read[0].Value() != "10" || s.read[1].Value() != "12" || s.started[0].Value() != "2026-01-02" {
		t.Errorf("prefilled %q %q %q", s.read[0].Value(), s.read[1].Value(), s.started[0].Value())
	}
	if !strings.Contains(trackingHint(tracks[2]), "no id") || !strings.Contains(trackingHint(tracks[1]), "not logged in") {
		t.Errorf("hints %q, %q", trackingHint(tracks[2]), trackingHint(tracks[1]))
	}
	if c := s.changes(); len(c) != 0 {
		t.Errorf("unchanged: %+v", c)
	}

	// Kitsu on as shown: its suggestion syncs as a read; AniList's chapters set exactly
	s = newTrackingState(manga, tracks)
	s.on[1].SetOn(true)
	s.read[0].SetValue("4")
	c := s.changes()
	if len(c) != 2 || c[0].tracker != "anilist" || c[0].req.Progress == nil || *c[0].req.Progress != 4 || c[0].req.Started != nil ||
		c[1].tracker != "kitsu" || c[1].off || c[1].req.Progress != nil || c[1].req.Started != nil {
		t.Errorf("changes %+v", c)
	}
	// AniList off
	s = newTrackingState(manga, tracks)
	s.on[0].SetOn(false)
	if c := s.changes(); len(c) != 1 || !c[0].off {
		t.Errorf("off %+v", c)
	}

	if line := trackingLine(tracks, "alt+k"); line != "tracking: AniList 10 since 2026-01-02 (alt+k)" {
		t.Errorf("header %q", line)
	}
	if line := trackingLine(tracks[1:], "alt+k"); !strings.Contains(line, "none") {
		t.Errorf("header %q", line)
	}
}
