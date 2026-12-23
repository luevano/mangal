package health

import (
	"testing"
	"time"
)

func manga(check string, id int64, part string) Finding {
	return Finding{Check: check, Part: part, Network: true, Subject: Subject{Kind: "manga", ID: id, Name: "m"}}
}

// A run of some checks replaces only what those found, L11 only the sources it looked up.
func TestSavedWith(t *testing.T) {
	at := time.Unix(1000, 0)
	s := Saved{}.With(Report{network: []Finding{manga("G2", 1, ""), manga("L11", 2, "p/a"), manga("L11", 3, "p/b/c")}, Errors: []string{"p: down"}}, Options{Network: true}, at)
	if !s.Checked.Equal(at) || len(s.Findings) != 3 || len(s.Errors) != 1 {
		t.Fatalf("full run %+v", s)
	}
	s = s.With(Report{}, Options{Network: true, Only: []string{"L11"}, Sources: func(_, id string) bool { return id == "b/c" }}, at.Add(time.Hour))
	if !s.Checked.Equal(at) || len(s.Findings) != 2 || s.Findings[0].Check != "G2" || s.Findings[1].Subject.ID != 2 {
		t.Errorf("partial run %+v", s)
	}
}

// What stopped holding goes: a manga that got a source leaves L14, one's L11 with another source.
func TestKeepNetworkStale(t *testing.T) {
	l14 := Finding{Check: "L14", Part: "link", Network: true, Subject: Subject{Kind: "library", Name: "library"},
		Items: []Finding{manga("L14", 1, ""), manga("L14", 2, "")},
		Fix:   Fix{Action: &Action{Kind: ActionSources, Mangas: []int64{1, 2}}}}
	l14.say("health.message.without_provider_mangadex_has", map[string]string{"n": "2"})
	next := Report{sources: map[int64]string{1: "p/a", 3: "p/new"}}
	next.keepNetwork([]Finding{l14, manga("L11", 1, "p/a"), manga("L11", 3, "p/old"), manga("G2", 1, "")})
	if len(next.Findings) != 2 || next.Findings[1].Subject.ID != 1 {
		t.Fatalf("%+v", next.Findings)
	}
	if f := next.Findings[0]; len(f.Items) != 1 || f.MessageArgs["n"] != "1" || len(f.Fix.Action.Mangas) != 1 || len(l14.Fix.Action.Mangas) != 2 {
		t.Errorf("L14 %+v", f)
	}
}
