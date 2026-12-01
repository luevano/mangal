package health

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

type loader struct{ info libmangal.ProviderInfo }

func (l loader) String() string                                   { return l.info.Name }
func (l loader) Info() libmangal.ProviderInfo                     { return l.info }
func (l loader) Load(context.Context) (libmangal.Provider, error) { return nil, nil }

type fakeManager struct {
	watch.Manager
	list []watch.Watch
	err  error
}

func (f fakeManager) List(context.Context) ([]watch.Watch, error) { return f.list, f.err }

func al(raw string) metadata.ID {
	return metadata.ID{Raw: raw, Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}
}

var now = time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)

// newChecker is a library shaped like David's (provider directories, [alid-N] folders,
// adopted folders without a source) with watches that have every kind of problem.
func newChecker(t *testing.T) Checker {
	t.Helper()
	data, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = data.Close() })
	lib := storage.Library{DB: data}
	record := func(parent, dir, provider, mangaID, title string, numbers ...float32) {
		for _, n := range numbers {
			dl := storage.Download{Path: filepath.Join(parent, dir, fmt.Sprintf("%g.cbz", n)), Provider: provider, MangaID: mangaID,
				MangaTitle: title, Chapter: n, Format: "CBZ"}
			if err := lib.RecordDownload(parent, dir, dl); err != nil {
				t.Fatal(err)
			}
		}
	}
	adopt := func(parent, dir, title string, ids ...metadata.ID) {
		if err := lib.RememberMangaDir(parent, dir, libmangal.MangaDirInfo{MetadataIDs: ids}); err != nil {
			t.Fatal(err)
		}
		if _, err := data.Exec(`UPDATE library_mangas SET title = ? WHERE dir = ?`, title, dir); err != nil {
			t.Fatal(err)
		}
		record(parent, dir, "", "", title, 1)
	}
	bind := func(provider, mangaID, id string) {
		if err := (storage.Bindings{DB: data}).Set(storage.Binding{Provider: provider, MangaID: mangaID, Source: metadata.IDCodeAnilist, ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	md := "/dl/mango-mangadex"
	// 1: watched, gaps 3, 4 and 6 (6 skipped by the watch), a .5 that isn't a gap
	record(md, "One-Punch Man (2012) [alid-74347]", "mango-mangadex", "opm", "One-Punch Man", 1, 2, 5, 5.5, 7)
	bind("mango-mangadex", "opm", "74347")
	// 2: the same AniList id, adopted
	adopt(md, "Onepunch-Man [alid-74347]", "Onepunch-Man", al("74347"))
	// 3: bound to another id than its folder tag, watched on two providers
	record(md, "Berserk (1989) [alid-30002]", "mango-mangadex", "berserk", "Berserk", 1, 2)
	bind("mango-mangadex", "berserk", "21")
	// a Kitsu id to pick (the backups found two)
	if _, err := lib.SetLinkPick(storage.LinkPick{Manga: 3, Source: metadata.IDCodeKitsu, AniList: "21", Found: now,
		Candidates: []storage.LinkCandidate{{ID: "30", From: "mango-mangadex"}, {ID: "31", From: storage.FromKitsu}}}); err != nil {
		t.Fatal(err)
	}
	// 4: its provider is gone, no AniList link
	record("/dl/mango-old", "Vagabond", "mango-old", "vag", "Vagabond", 1)
	// 5: in another provider's directory than its watch's
	adopt("/dl/AsuraScans", "Dungeon Odyssey [alid-555]", "Dungeon Odyssey", al("555"))
	// 6: on Weeb Central, watched on MangaDex by a placeholder id
	if err := lib.RememberMangaDir("/dl/Weeb Central", "Yomi no Tsugai [alid-136899]", libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{al("136899")}}); err != nil {
		t.Fatal(err)
	}
	record("/dl/Weeb Central", "Yomi no Tsugai [alid-136899]", "mango-weebcentral", "01J", "Yomi no Tsugai", 1)
	// 7 and 8: MangaSee downloads migrated to Weeb Central, one watched
	for i, title := range []string{"Gachiakuta", "Kagurabachi"} {
		dl := storage.Download{Path: fmt.Sprintf("/dl/MangaSee/%s/1.cbz", title), Provider: "mango-weebcentral", MangaID: title, MangaTitle: title,
			Chapter: 1, Format: "CBZ", ChapterURL: fmt.Sprintf("https://mangasee123.com/read-online/%s-chapter-%d.html", title, i+1)}
		if err := lib.RecordDownload("/dl/MangaSee", title, dl); err != nil {
			t.Fatal(err)
		}
	}

	if err := lib.SetStatuses(map[int64]string{2: string(metadata.StatusFinished), 4: string(metadata.StatusHiatus)}, now); err != nil {
		t.Fatal(err)
	}
	f32 := func(n float32) *float32 { return &n }
	watches := []watch.Watch{
		{ID: 1, Provider: "mango-mangadex", MangaID: "opm", Title: "One-Punch Man", LibraryManga: 1, Enabled: true,
			Skip: []float32{6}, Failures: 3, LastError: "boom", Added: now.Add(-24 * time.Hour)},
		{ID: 2, Provider: "mango-weebcentral", MangaID: "bk", Title: "Berserk", LibraryManga: 3, Enabled: true,
			Retry: []float32{3}, Added: now},
		{ID: 3, Provider: "mango-mangadex", MangaID: "berserk", Title: "Berserk", Enabled: true, Added: now},
		{ID: 4, Provider: "mango-mangadex", MangaID: "doro", Title: "Dorohedoro", NeedsRelink: true,
			RelinkReason: "moved from mango-mangasee", Added: now},
		{ID: 5, Provider: "mango-gone", MangaID: "k", Title: "Kingdom", Enabled: true, Added: now, ProviderMissing: true},
		{ID: 6, Provider: "mango-mangasee", MangaID: "blame", Title: "Blame", Enabled: true, Schedule: "bogus",
			Added: now.Add(-200 * 24 * time.Hour), From: f32(10)},
		{ID: 7, Provider: "mango-mangadex", MangaID: "dg", Title: "Dungeon Odyssey", Enabled: true, Added: now,
			Bindings:     []storage.Binding{{Source: metadata.IDCodeAnilist, ID: "555"}},
			LibraryIssue: "in the library under AsuraScans (Dungeon Odyssey): move it there (X in the library)", LibraryElsewhere: true},
		{ID: 8, Provider: "mango-mangadex", MangaID: "title:Yomi no Tsugai", Title: "Yomi no Tsugai", Enabled: true, Added: now,
			NeedsRelink: true, RelinkReason: "placeholder manga id", LibraryManga: 6,
			Bindings:     []storage.Binding{{Source: metadata.IDCodeAnilist, ID: "136899"}},
			LibraryIssue: "in the library under Weeb Central (Yomi no Tsugai): move it there (X in the library)", LibraryElsewhere: true},
		{ID: 9, Provider: "mango-weebcentral", MangaID: "Gachiakuta", Title: "Gachiakuta", LibraryManga: 7, Added: now},
	}
	// 9: no chapters
	if err := lib.RememberMangaDir(md, "Empty", libmangal.MangaDirInfo{}); err != nil {
		t.Fatal(err)
	}
	return Checker{
		Library: lib,
		FS:      newFS(t),
		ProviderName: func(p libmangal.ProviderInfo) string {
			switch p.ID {
			case "mango-weebcentral":
				return "Weeb Central"
			case "mango-mangasee":
				return "MangaSee"
			}
			return p.ID
		},
		MangaName: func(_ libmangal.ProviderInfo, m mangadata.Manga) string {
			if m.Metadata() != nil {
				return m.Metadata().Title()
			}
			return m.Info().Title
		},
		Metadata: func(_ context.Context, ids [][]metadata.ID, _ bool) ([]metadata.Metadata, error) {
			metas := make([]metadata.Metadata, len(ids))
			for i, mangaIDs := range ids {
				for _, id := range mangaIDs {
					switch id.Raw {
					case "74347":
						metas[i] = titled("One-Punch Man (2012) [alid-74347]")
					case "21":
						metas[i] = titled("Berserk")
					}
				}
			}
			return metas, nil
		},
		Watches: fakeManager{list: watches},
		Loaders: []libmangal.ProviderLoader{
			loader{libmangal.ProviderInfo{ID: "mango-mangadex", Name: "MangaDex"}},
			loader{libmangal.ProviderInfo{ID: "mango-weebcentral", Name: "Weeb Central", Website: "https://weebcentral.com/",
				History: []libmangal.ProviderAlias{{ID: "mango-mangasee", Name: "MangaSee", Website: "https://mangasee123.com/"}}}},
		},
		OldIDs: func() ([]storage.OldID, error) {
			return []storage.OldID{{Old: "mango-mangasee", New: "mango-weebcentral", Name: "Weeb Central", Watches: 1}}, nil
		},
		Accounts: func() (Accounts, error) {
			return Accounts{
				Notices: []string{"old cache converted"},
				Logins:  []Login{{Service: "Kitsu", Message: "the login of \"x\" expired", Command: "mangal kitsu"}},
				Skipped: []error{errors.New("provider /p/broken: bad bundle")},
				Notify:  watch.NotifyBoth,
			}, nil
		},
		Config: func() ([]ConfigKey, error) {
			return []ConfigKey{{Key: "serve.wbe", Suggestion: "serve.web"}, {Key: "old.key"},
				{Key: "library.path", Retired: true, Reason: "the library is download.path"}}, nil
		},
		Root:         "/dl",
		ProviderDirs: true,
		Backoff:      3,
		Now:          func() time.Time { return now },
	}
}

type titledMeta struct {
	metadata.Metadata
	title string
}

func (m titledMeta) Title() string { return m.title }

func titled(title string) metadata.Metadata { return titledMeta{title: title} }

// newFS is the download directory of newChecker's library: Vagabond's folder is gone,
// One-Punch Man is marked, Berserk's marker is another manga's, Yomi no Tsugai's is
// broken, the MangaSee directory is Weeb Central's old one, a folder isn't in the library,
// the trash has a file.
func newFS(t *testing.T) afero.Fs {
	t.Helper()
	fsys := afero.NewMemMapFs()
	file := func(path, content string) {
		if err := afero.WriteFile(fsys, path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	md := "/dl/mango-mangadex/"
	marker := func(dir string, info libmangal.MangaDirInfo) {
		if err := libmangal.WriteMangaDirInfo(fsys, dir, info, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	marker(md+"One-Punch Man (2012) [alid-74347]", libmangal.MangaDirInfo{Provider: "mango-mangadex", Manga: mangadata.MangaInfo{ID: "opm", Title: "One-Punch Man"}, MetadataIDs: []metadata.ID{al("74347")}})
	file(md+"Onepunch-Man [alid-74347]/1.cbz", "x")
	marker(md+"Berserk (1989) [alid-30002]", libmangal.MangaDirInfo{Provider: "mango-mangadex", Manga: mangadata.MangaInfo{ID: "guts", Title: "Berserk"}})
	file(md+"Empty/cover.jpg", "x")
	file(md+"Stray/1.cbz", "x")
	file("/dl/AsuraScans/Dungeon Odyssey [alid-555]/1.cbz", "x")
	file("/dl/Weeb Central/Yomi no Tsugai [alid-136899]/.libmangal.json", "{")
	file("/dl/MangaSee/Gachiakuta/1.cbz", "x")
	file("/dl/MangaSee/Kagurabachi/1.cbz", "x")
	file("/dl/.mangal-trash/2026-10-12 10-00-00/mango-mangadex/x/1.cbz", "12345")
	return fsys
}

type want struct {
	check    string
	severity Severity
	kind     string
	id       int64
	// command is one of its fix's commands, message part of its message ("" for any)
	command, message string
}

func find(report Report, w want) (Finding, bool) {
	for _, f := range report.Findings {
		if f.Check == w.check && f.Subject.Kind == w.kind && f.Subject.ID == w.id && strings.Contains(f.Message, w.message) {
			return f, true
		}
	}
	return Finding{}, false
}

func TestRun(t *testing.T) {
	report, err := newChecker(t).Run(context.Background(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Errors) != 0 {
		t.Errorf("errors: %v", report.Errors)
	}
	wants := []want{
		{"W1", Error, "watch", 4, "mangal watch move 4", "moved from mango-mangasee"},
		{"W2", Error, "watch", 7, "mangal library move 5 mango-mangadex --id dg", "not in library"},
		{"W1", Error, "watch", 8, "mangal watch move 8 mango-weebcentral --id 01J", "placeholder"},
		{"W2", Info, "watch", 8, "mangal watch move 8 mango-weebcentral --id 01J", "re-link first"},
		{"W13", Info, "watch", 9, "mangal watch move 9", "Gachiakuta is MangaSee's"},
		{"L10", Info, "manga", 8, "mangal library move 8 mango-weebcentral", "Kagurabachi is MangaSee's"},
		{"W3", Info, "watch", 4, "mangal watch resume 4", "paused"},
		{"W4", Error, "watch", 1, "mangal watch check 1", "backing off"},
		{"W5", Info, "watch", 6, "mangal watch hold 6 hiatus", "200 days"},
		{"W6", Error, "watch", 5, "mangal watch move 5 <provider>", "mango-gone"},
		{"W8", Warning, "watch", 6, "mangal migrate", "now mango-weebcentral"},
		{"W9", Warning, "watch", 6, "mangal watch set 6 --schedule ''", "bogus"},
		{"W10", Info, "library", 0, "mangal health --only W10", "4 mangas aren't watched: 2 ongoing/unknown, 1 on hiatus, 1 finished"},
		{"W11", Warning, "manga", 3, "mangal watch pause 2", "2 providers"},
		{"G1", Warning, "manga", 1, "mangal watch check 1 --gaps", "2 chapters missing: 3-4"},
		{"G3", Warning, "watch", 2, "mangal watch check 2", "3"},
		{"M1", Warning, "manga", 4, "mangal library scan --check", "no AniList link"},
		{"M3", Warning, "manga", 3, "mangal library bind 3 --rename", "AniList links disagree: 21"},
		{"M3", Warning, "manga", 3, "mangal library bind 3 --kitsu 31 --apply", "Kitsu: pick between 30 (mango-mangadex) and 31 (Kitsu mapping)"},
		{"M6", Warning, "manga", 1, "mangal library merge 1 2", "AniList 74347 is in 2 folders, keep 1"},
		{"L3", Warning, "provider", 0, "mangal migrate", "mango-mangasee"},
		{"L7", Warning, "manga", 4, "mangal library move 4 <provider>", "mango-old"},
		{"A1", Info, "account", 0, "mangal kitsu", "expired"},
		{"A3", Warning, "config", 0, "mangal config set serve.web <value>", `did you mean "serve.web"`},
		{"A3", Warning, "config", 0, "mangal config clean --apply", "does nothing"},
		{"A3", Info, "config", 0, "mangal config clean --apply", "no longer used"},
		{"L1", Warning, "manga", 4, "mangal library scan", "mango-old/Vagabond"},
		{"L2", Warning, "library", 0, "mangal library scan --mark", "5 folders without a .libmangal.json: 4 can be marked, 1 with nothing"},
		{"L4", Warning, "directory", 0, "mangal library rename", "MangaSee is Weeb Central's old directory name"},
		{"L5", Warning, "library", 0, "mangal library rename", "Berserk (1989) [alid-30002] -> Berserk"},
		{"L6", Info, "library", 0, "mangal library trash empty", "1 file (5 B) in the trash"},
		{"L8", Info, "manga", 9, "mangal library scan", "no chapters recorded"},
		{"L9", Warning, "library", 0, "mangal library scan", "mango-mangadex/Stray"},
		{"M3", Warning, "manga", 3, "mangal library mark 3", "says mango-mangadex guts"},
		{"M4", Warning, "manga", 6, "mangal library mark 6", "broken .libmangal.json"},
	}
	for _, w := range wants {
		f, ok := find(report, w)
		switch {
		case !ok:
			t.Errorf("%s on %s %d: missing", w.check, w.kind, w.id)
		case f.Severity != w.severity:
			t.Errorf("%s on %s %d: severity %s, want %s", w.check, w.kind, w.id, f.Severity, w.severity)
		case w.command != "" && !slices.Contains(f.Fix.Commands, w.command):
			t.Errorf("%s on %s %d: commands %q, want %q", w.check, w.kind, w.id, f.Fix.Commands, w.command)
		case !strings.Contains(f.Message, w.message):
			t.Errorf("%s on %s %d: message %q, want %q in it", w.check, w.kind, w.id, f.Message, w.message)
		}
	}
	// not problems: the linked manga isn't unwatched, OPM's folder tag agrees, the watch
	// with a .5 has no gap at 5.5, a watched manga with a from has no gap below it
	for _, w := range []want{{check: "W10", kind: "manga", id: 1}, {check: "M3", kind: "manga", id: 1}, {check: "M1", kind: "manga", id: 2},
		{check: "W10", kind: "manga", id: 3}, {check: "G1", kind: "manga", id: 3}} {
		if f, ok := find(report, w); ok {
			t.Errorf("unexpected %+v", f)
		}
	}
	actions := map[string]string{}
	for _, f := range report.Findings {
		if a := f.Fix.Action; a != nil {
			actions[fmt.Sprintf("%s %s %d", f.Check, f.Subject.Kind, f.Subject.ID)+" "+a.Kind] = fmt.Sprintln(a.Watch, a.Source, a.IDs, a.Mangas)
		}
	}
	for k, v := range map[string]string{
		"W3 watch 4 resume": "4  [] []\n",
		"M6 manga 1 merge":  "0  [] [1 2]\n",
		"M3 manga 3 pick":   "0 kt [30 31] []\n",
		"M3 manga 3 link":   "0 al [21 30002] []\n",
	} {
		if actions[k] != v {
			t.Errorf("action %s: %q, want %q (all %v)", k, actions[k], v, actions)
		}
	}
	w10, _ := find(report, want{check: "W10", kind: "library"})
	var items []string
	for _, i := range w10.Items {
		items = append(items, fmt.Sprintf("%d %s %s", i.Subject.ID, i.Message, i.Fix.Commands))
	}
	if want := []string{
		"5 status unknown, not watched [mangal watch add <provider> 'Dungeon Odyssey']",
		"8 status unknown, not watched [mangal watch add mango-weebcentral Kagurabachi]",
		"4 on hiatus, not watched [mangal watch add <provider> Vagabond]",
		"2 finished, not watched (fine) [mangal watch add <provider> Onepunch-Man]",
	}; !slices.Equal(items, want) {
		t.Errorf("W10 items %q, want %q", items, want)
	}
	m4 := 0
	for _, f := range report.Findings {
		if f.Check == "M4" {
			m4++
		}
		if f.Check == "L5" && len(f.Items) != 1 {
			t.Errorf("L5 items %+v", f.Items)
		}
	}
	if m4 != 1 {
		t.Errorf("%d M4 findings, want 1", m4)
	}
	var a1 []string
	for _, f := range report.Findings {
		if f.Check == "A1" {
			a1 = append(a1, f.Subject.Name)
		}
	}
	if !slices.Equal(a1, []string{"Discord", "Lua providers", "Kitsu", "storage"}) {
		t.Errorf("A1 %v", a1)
	}
	// errors first, by category
	if f := report.Findings[0]; f.Category != Watches || f.Severity != Error {
		t.Errorf("first finding %+v", f)
	}
	if report.Counts.Total() != len(report.Findings) || report.Counts.Error != 5 || report.Counts.ByCategory[Gaps] != 2 {
		t.Errorf("counts %+v", report.Counts)
	}
}

func TestRunNetwork(t *testing.T) {
	c := newChecker(t)
	lib := c.Library
	for _, dl := range []storage.Download{
		{Path: "/dl/mango-mangadex/Kagurabachi/1.cbz", Provider: "mango-mangadex", MangaID: "kagura", MangaTitle: "Kagurabachi", Chapter: 1, Format: "CBZ"},
		{Path: "/dl/mango-mangadex/Kagurabachi/2.cbz", Provider: "mango-mangadex", MangaID: "kagura", MangaTitle: "Kagurabachi", Chapter: 2, Format: "CBZ"},
		{Path: "/dl/mango-mangadex/Gone/1.cbz", Provider: "mango-mangadex", MangaID: "gone", MangaTitle: "Gone", Chapter: 1, Format: "CBZ"},
		{Path: "/dl/mango-mangadex/Done/1.cbz", Provider: "mango-mangadex", MangaID: "done", MangaTitle: "Done", Chapter: 1, Format: "CBZ"},
	} {
		if err := lib.RecordDownload("/dl/mango-mangadex", filepath.Base(filepath.Dir(dl.Path)), dl); err != nil {
			t.Fatal(err)
		}
	}
	kagura, _, _ := lib.MangaBySource("mango-mangadex", "kagura")
	done, _, _ := lib.MangaBySource("mango-mangadex", "done")
	_ = lib.SetStatuses(map[int64]string{kagura.ID: string(metadata.StatusReleasing), done.ID: string(metadata.StatusFinished)}, now)
	var asked []string
	var fetched bool
	c.Statuses = func(_ context.Context, _ []storage.Manga, _ []storage.Binding, fetch bool) error {
		fetched = fetch
		return nil
	}
	c.Chapters = func(_ context.Context, provider string, mangas []ProviderManga, _ func(string), done func(int, ProviderChapters, error)) error {
		for i, m := range mangas {
			asked = append(asked, fmt.Sprintf("%s %s %v", provider, m.MangaID, m.Have))
			switch m.MangaID {
			case "kagura":
				done(i, ProviderChapters{New: []float32{3, 4, 5}}, nil)
			case "gone":
				done(i, ProviderChapters{}, fmt.Errorf("manga %q: %w", m.MangaID, watch.ErrMangaNotFound))
			default:
				done(i, ProviderChapters{}, nil)
			}
		}
		return nil
	}
	if _, err := c.Run(context.Background(), Options{Only: []string{"W12"}}); err == nil || !strings.Contains(err.Error(), "--network") {
		t.Errorf("W12 without --network: %v", err)
	}
	report, err := c.Run(context.Background(), Options{Network: true, Only: []string{"watches"}})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(asked)
	// not the finished or hiatus ones, nor those without an installed source
	if want := []string{"mango-mangadex gone [1]", "mango-mangadex kagura [1 2]"}; !slices.Equal(asked, want) || !fetched || !report.Network {
		t.Errorf("asked %q, want %q (statuses fetched %v)", asked, want, fetched)
	}
	if _, ok := find(report, want{check: "W12", kind: "manga", id: kagura.ID, message: "3 new chapters on mango-mangadex (up to 5): watch it?"}); !ok {
		t.Errorf("no W12 for Kagurabachi: %+v", report.Findings)
	}
	gone, _, _ := lib.MangaBySource("mango-mangadex", "gone")
	if f, ok := find(report, want{check: "W12", kind: "manga", id: gone.ID, message: "not found on mango-mangadex"}); !ok || f.Fix.Commands[0] != fmt.Sprintf("mangal library move %d mango-mangadex", gone.ID) {
		t.Errorf("no W12 for Gone: %+v", f)
	}
	// offline: no W12, nothing asked
	asked = nil
	report, _ = newChecker(t).Run(context.Background(), Options{})
	if slices.ContainsFunc(report.Findings, func(f Finding) bool { return f.Check == "W12" }) || len(asked) != 0 {
		t.Errorf("offline run asked %v", asked)
	}
}

func TestRunOnly(t *testing.T) {
	c := newChecker(t)
	report, err := c.Run(context.Background(), Options{Only: []string{"gaps", "m6"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if f.Category != Gaps && f.Check != "M6" {
			t.Errorf("not asked for: %+v", f)
		}
	}
	if report.Counts.Total() != 3 {
		t.Errorf("got %d findings, want G1, G3, M6", report.Counts.Total())
	}
	if _, err := c.Run(context.Background(), Options{Only: []string{"nope"}}); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown name: %v", err)
	}
}

// a part that doesn't load skips only the checks that need it
func TestRunFailedPart(t *testing.T) {
	c := newChecker(t)
	c.Watches = fakeManager{err: errors.New("server down")}
	report, err := c.Run(context.Background(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]bool{}
	for _, f := range report.Findings {
		checks[f.Check] = true
	}
	for _, id := range []string{"W1", "W10", "G1", "G3"} {
		if checks[id] {
			t.Errorf("%s ran without the watches", id)
		}
	}
	for _, id := range []string{"M1", "M3", "M6", "L3", "L7", "A1"} {
		if !checks[id] {
			t.Errorf("%s didn't run", id)
		}
	}
	if len(report.Errors) == 0 || !strings.Contains(report.Errors[0], "server down") || !slices.ContainsFunc(report.Errors, func(e string) bool { return strings.HasPrefix(e, "W1 skipped") }) {
		t.Errorf("errors %q", report.Errors)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Run(ctx, Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestMissingNumbers(t *testing.T) {
	for _, tt := range []struct {
		have  []float32
		from  float32
		skip  []float32
		want  []int
		label string
	}{
		{[]float32{1, 2, 3}, -1, nil, nil, "none"},
		{[]float32{1, 4}, -1, nil, []int{2, 3}, "between"},
		{[]float32{0.5, 2.5}, -1, nil, []int{1, 2}, "from halves"},
		{[]float32{1, 1.5, 3}, -1, nil, []int{2}, "a .5 isn't one"},
		{[]float32{1, 6}, 3, []float32{5}, []int{4}, "from and skip"},
		{[]float32{1, 3, 20231005}, -1, nil, []int{2}, "a date isn't a gap"},
		{[]float32{float32(math.NaN()), 1, 3, float32(math.Inf(1))}, -1, nil, []int{2}, "nan and inf"},
	} {
		if got := missingNumbers(tt.have, tt.from, tt.skip); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.label, got, tt.want)
		}
	}
	if got := formatRanges([]int{2, 3, 4, 7, 9, 10}); got != "2-4, 7, 9-10" {
		t.Errorf("ranges %q", got)
	}
}

func TestDismiss(t *testing.T) {
	c := newChecker(t)
	c.Ignores = func() ([]storage.HealthIgnore, error) {
		return []storage.HealthIgnore{{Check: "M3", Subject: "manga/3/al"}, {Check: "W10", Subject: "manga/5"}, {Check: "L6", Subject: "library/trash"}}, nil
	}
	report, err := c.Run(context.Background(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Dismissed != 3 {
		t.Errorf("%d dismissed, want 3", report.Dismissed)
	}
	for _, f := range report.Findings {
		switch {
		case f.Key == "M3/manga/3/al" || f.Check == "L6":
			t.Errorf("dismissed %s shown", f.Key)
		case f.Check == "W10":
			if !strings.HasSuffix(f.Message, "(1 dismissed)") || slices.ContainsFunc(f.Items, func(i Finding) bool { return i.Subject.ID == 5 }) {
				t.Errorf("W10 %q, items %+v", f.Message, f.Items)
			}
		case f.Check == "M3" && f.Key != "M3/manga/3/pick-kt" && f.Key != "M3/manga/3/marker":
			t.Errorf("M3 key %q", f.Key)
		}
	}
	all, err := c.Run(context.Background(), Options{All: true})
	if err != nil {
		t.Fatal(err)
	}
	trash, ok := find(all, want{check: "L6", kind: "library"})
	if !ok || !trash.Dismissed || trash.Key != "L6/library/trash" || all.Counts.Total() != report.Counts.Total() {
		t.Errorf("with all: %+v, counts %+v vs %+v", trash, all.Counts, report.Counts)
	}
	if check, subject, err := SplitKey("m3/manga/3/al"); check != "M3" || subject != "manga/3/al" || err != nil {
		t.Errorf("split: %s %s %v", check, subject, err)
	}
	if _, _, err := SplitKey("Z9/manga/3"); err == nil {
		t.Error("unknown check split")
	}
}

type idMeta struct {
	metadata.Metadata
	id, title string
}

func (m idMeta) Title() string   { return m.title }
func (m idMeta) ID() metadata.ID { return al(m.id) }

// networkChecker is newChecker with fakes for the network checks: MangaDex answers
// (One-Punch Man has chapter 3, lists 4 as unavailable), Weeb Central is behind a
// Cloudflare challenge, AniList finds Vagabond and nothing good for the rest.
func networkChecker(t *testing.T) (Checker, *[]string) {
	c := newChecker(t)
	var asked []string
	c.Chapters = func(_ context.Context, provider string, mangas []ProviderManga, _ func(string), done func(int, ProviderChapters, error)) error {
		for i, m := range mangas {
			asked = append(asked, "chapters "+provider+" "+m.MangaID)
			if m.MangaID == "opm" {
				done(i, ProviderChapters{Listed: []float32{1, 2, 3, 5, 5.5, 7}, Unavailable: []float32{4}}, nil)
			} else {
				done(i, ProviderChapters{}, nil)
			}
		}
		return nil
	}
	c.Probe = func(_ context.Context, provider string, m ProviderManga) Probe {
		asked = append(asked, "probe "+provider+" "+m.MangaID)
		if provider == "mango-weebcentral" {
			return Probe{Err: errors.New("site down: cloudflare challenge, enable flaresolverr"), Took: time.Second}
		}
		return Probe{Took: 1234 * time.Millisecond, Statuses: []string{"cloudflare challenge on mangadex.org, solving with flaresolverr"}, Account: "free device"}
	}
	c.SearchAnilist = func(_ context.Context, queries []metadata.Query) ([]metadata.Match, []bool, error) {
		matches := make([]metadata.Match, len(queries))
		found := make([]bool, len(queries))
		for i, q := range queries {
			asked = append(asked, "anilist "+q.Titles[0])
			found[i] = true
			if q.Titles[0] == "Vagabond" {
				matches[i] = metadata.Match{Metadata: idMeta{id: "656", title: "Vagabond"}, Score: 1}
			} else {
				matches[i] = metadata.Match{Metadata: idMeta{id: "1", title: "Something Else"}, Score: 0.3}
			}
		}
		return matches, found, nil
	}
	return c, &asked
}

func TestRunNetworkChecks(t *testing.T) {
	c, asked := networkChecker(t)
	report, err := c.Run(context.Background(), Options{Network: true, Only: []string{"G2", "A2", "M1"}})
	if err != nil {
		t.Fatal(err)
	}
	g2, ok := find(report, want{check: "G2", kind: "manga", id: 1})
	if !ok || g2.Severity != Warning || g2.Message != "1 of 2 missing chapters on mango-mangadex, downloadable: 3" ||
		!slices.Equal(g2.Details, []string{"listed as unavailable: 4"}) ||
		!slices.Equal(g2.Fix.Commands, []string{"mangal watch check 1 --gaps", "mangal watch set 1 --skip 4"}) || !g2.Network || g2.Key != "G2/manga/1" {
		t.Errorf("G2 %+v", g2)
	}
	// G1 leaves the fix to G2, which knows what the provider has
	if g1, ok := find(report, want{check: "G1", kind: "manga", id: 1}); ok {
		t.Errorf("G1 not asked for: %+v", g1)
	}
	gaps, err := c.Run(context.Background(), Options{Network: true, Only: []string{"G1", "G2"}})
	if err != nil {
		t.Fatal(err)
	}
	if g1, ok := find(gaps, want{check: "G1", kind: "manga", id: 1}); !ok || len(g1.Fix.Commands) != 0 || g1.Fix.Note != "G2 has the fix: which ones the provider has" {
		t.Errorf("G1 %+v", g1)
	}
	// the challenged provider isn't asked for chapters
	for _, a := range *asked {
		if strings.HasPrefix(a, "chapters mango-weebcentral") {
			t.Errorf("asked %s", a)
		}
	}
	wc, ok := find(report, want{check: "A2", kind: "provider", message: "Cloudflare"})
	if !ok || wc.Subject.Name != "mango-weebcentral" || wc.Severity != Warning || wc.Fix.Commands[0] != "mangal config set providers.headless.use_flaresolverr true" || wc.Key != "A2/provider/mango-weebcentral" {
		t.Errorf("A2 weebcentral %+v", wc)
	}
	sum, ok := find(report, want{check: "A2", kind: "providers"})
	if !ok || sum.Message != "1 of 2 providers answered" || len(sum.Items) != 1 ||
		sum.Items[0].Message != "answered in 1.2s, through a Cloudflare challenge; account: free device" || sum.Items[0].Key != "A2/provider/mango-mangadex" {
		t.Errorf("A2 summary %+v", sum)
	}
	vag, ok := find(report, want{check: "M1", kind: "manga", id: 4})
	if !ok || vag.Fix.Action == nil || !slices.Equal(vag.Fix.Action.IDs, []string{"656"}) || vag.Fix.Commands[0] != "mangal library bind 4 --anilist 656" ||
		!strings.Contains(vag.Details[0], `an AniList search found 656 "Vagabond"`) {
		t.Errorf("M1 Vagabond %+v", vag)
	}
	bad, ok := find(report, want{check: "M1", kind: "manga", id: 9})
	if !ok || bad.Fix.Action != nil || !strings.Contains(bad.Details[0], "not a good match") {
		t.Errorf("M1 bad match %+v", bad)
	}
	// manga 2 is linked through its folder tag, not searched
	if slices.Contains(*asked, "anilist Onepunch-Man") {
		t.Errorf("asked %q", *asked)
	}

	// offline: nothing asked, the network findings kept while they hold
	*asked = nil
	offline, err := c.Run(context.Background(), Options{})
	if err != nil || len(*asked) != 0 {
		t.Fatalf("offline: %v, asked %q", err, *asked)
	}
	kept := KeepNetwork(report, offline)
	for _, w := range []want{{check: "G2", kind: "manga", id: 1}, {check: "A2", kind: "providers"}, {check: "A2", kind: "provider", message: "Cloudflare"}} {
		if _, ok := find(kept, w); !ok {
			t.Errorf("not kept: %+v", w)
		}
	}
	if f, _ := find(kept, want{check: "M1", kind: "manga", id: 4}); f.Fix.Action == nil {
		t.Errorf("M1's match not kept: %+v", f)
	}
	if !kept.Network || kept.Counts.Total() != len(kept.Findings) {
		t.Errorf("kept counts %+v", kept.Counts)
	}
}

func TestChaptersOf(t *testing.T) {
	ch := func(n float32, unavailable string) mangadata.Chapter {
		return chapter{mangadata.ChapterInfo{Number: n, Unavailable: unavailable}}
	}
	got := ChaptersOf([]mangadata.Chapter{ch(1, ""), ch(2, "expired"), ch(3, ""), ch(3, "expired"), ch(4, ""), ch(4.5, ""), ch(6, "paid")}, []float32{1, 3})
	if !slices.Equal(got.New, []float32{4, 4.5}) || !slices.Equal(got.Listed, []float32{1, 3, 4, 4.5}) || !slices.Equal(got.Unavailable, []float32{2, 6}) {
		t.Errorf("%+v", got)
	}
}

type chapter struct{ info mangadata.ChapterInfo }

func (c chapter) String() string              { return "" }
func (c chapter) Info() mangadata.ChapterInfo { return c.info }
func (c chapter) Volume() mangadata.Volume    { return nil }

func TestHoldChecks(t *testing.T) {
	c := newChecker(t)
	now := c.Now()
	c.Watches = fakeManager{list: []watch.Watch{
		{ID: 10, Provider: "mango-mangadex", MangaID: "a", Title: "Held", Added: now, Hold: storage.HoldHiatus, Status: string(metadata.StatusFinished)},
		{ID: 11, Provider: "mango-mangadex", MangaID: "b", Title: "Hiatus", Enabled: true, Added: now.Add(-200 * 24 * time.Hour), Status: string(metadata.StatusHiatus)},
		{ID: 12, Provider: "mango-mangadex", MangaID: "c", Title: "Lost", Enabled: true, Added: now, Coverage: "the provider has 3 of the library's 20 chapters"},
		{ID: 13, Provider: "mango-mangadex", MangaID: "d", Title: "Moving", Enabled: true, Added: now,
			NeedsRelink: true, RelinkKind: storage.RelinkProvider, RelinkReason: "only has 60-63"},
	}}
	// its own ended, its library manga's hiatus applies
	conflict := watch.Watch{Hold: storage.HoldHiatus}
	conflict.Watch = storage.Watch{ID: 14, Provider: "mango-mangadex", MangaID: "e", Title: "Torn", Added: now, LibraryManga: 3, Hold: storage.HoldEnded}
	same := watch.Watch{Hold: storage.HoldEnded}
	same.Watch = storage.Watch{ID: 15, Provider: "mango-mangadex", MangaID: "f", Title: "Same", Added: now, LibraryManga: 4, Hold: storage.HoldEnded}
	c.Watches = fakeManager{list: append(c.Watches.(fakeManager).list, conflict, same)}
	report, err := c.Run(context.Background(), Options{Only: []string{"W1", "W3", "W5", "W14", "W15", "W16"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []want{
		{"W3", Info, "watch", 10, "mangal watch hold 10 --clear", "on hold: hiatus (finished on AniList)"},
		{"W14", Info, "watch", 11, "mangal watch hold 11 hiatus", "hiatus on AniList: put it on hold (hiatus)?"},
		{"W15", Warning, "watch", 12, "mangal watch hold 12 provider", "another provider? the provider has 3"},
		{"W1", Error, "watch", 13, "mangal watch move 13 <provider>", "needs a new provider, not checked: only has 60-63"},
		{"W16", Warning, "watch", 14, "mangal library hold 3 ended --no-check", "watch 14: ended, its library manga: hiatus"},
	} {
		f, ok := find(report, w)
		switch {
		case !ok:
			t.Errorf("%s on %d missing", w.check, w.id)
		case f.Severity != w.severity || !slices.Contains(f.Fix.Commands, w.command) || !strings.Contains(f.Message, w.message):
			t.Errorf("%s on %d: %+v", w.check, w.id, f)
		case f.Fix.Action == nil && w.check != "W1":
			t.Errorf("%s on %d: no action", w.check, w.id)
		}
	}
	if f, _ := find(report, want{check: "W15", kind: "watch", id: 12}); f.Fix.Action.Mark != watch.MarkProvider || f.Fix.Action.Reason == "" {
		t.Errorf("W15 action %+v", f.Fix.Action)
	}
	if f, _ := find(report, want{check: "W14", kind: "watch", id: 11}); f.Fix.Action.Kind != ActionHold || f.Fix.Action.Mark != storage.HoldHiatus {
		t.Errorf("W14 action %+v", f.Fix.Action)
	}
	if f, _ := find(report, want{check: "W16", kind: "watch", id: 14}); f.Fix.Action.Mark != storage.HoldHiatus || !slices.Contains(f.Fix.Commands, "mangal library hold 3 hiatus --no-check") {
		t.Errorf("W16 %+v", f.Fix)
	}
	for _, w := range []want{{check: "W14", kind: "watch", id: 10}, {check: "W5", kind: "watch", id: 11}, {check: "W16", kind: "watch", id: 15}} {
		if f, ok := find(report, w); ok {
			t.Errorf("unexpected %+v", f)
		}
	}
}

func TestCoverageNetwork(t *testing.T) {
	c, asked := networkChecker(t)
	c.CoverageMin = 0.5
	dl := storage.Download{Path: "/dl/mango-mangadex/Kagurabachi/1.cbz", Provider: "mango-mangadex", MangaID: "kagura", MangaTitle: "Kagurabachi", Chapter: 1, Format: "CBZ"}
	if err := c.Library.RecordDownload("/dl/mango-mangadex", "Kagurabachi", dl); err != nil {
		t.Fatal(err)
	}
	report, err := c.Run(context.Background(), Options{Network: true, Only: []string{"W15"}})
	if err != nil {
		t.Fatal(err)
	}
	var mangas []Finding
	for _, f := range report.Findings {
		if f.Check == "W15" && f.Subject.Kind == "manga" {
			mangas = append(mangas, f)
		}
	}
	// the fake lists no chapters of the unwatched mangas
	if len(mangas) == 0 || !mangas[0].Network || !strings.Contains(mangas[0].Message, "lists no chapters") || !strings.HasPrefix(mangas[0].Fix.Commands[0], "mangal library move") {
		t.Errorf("W15 %+v, asked %q", mangas, *asked)
	}
	// offline nothing is asked
	*asked = nil
	if _, err := c.Run(context.Background(), Options{Only: []string{"W15"}}); err != nil || len(*asked) != 0 {
		t.Errorf("offline: %v, asked %q", err, *asked)
	}
}

// TestSourceGone: L11 looks up each library manga's current source by id (not old-site
// ids, not uninstalled providers): not found is a finding (a watch's re-link or hold when
// watched, an info when finished), an error isn't, a provider without lookups by id is
// a note; the findings stay on offline runs while the source is still current.
func TestSourceGone(t *testing.T) {
	c := newChecker(t)
	var asked []string
	unsupported := false
	c.Lookup = func(_ context.Context, provider string, ids []string, done func(int, bool, error)) error {
		if provider == "mango-weebcentral" && unsupported {
			return fmt.Errorf("%s: %w", provider, libmangal.ErrMangaByIDUnsupported)
		}
		for i, id := range ids {
			asked = append(asked, provider+" "+id)
			switch id {
			case "berserk":
				done(i, false, nil)
			case "01J":
				done(i, false, errors.New("site down"))
			default:
				done(i, true, nil)
			}
		}
		return nil
	}
	report, err := c.Run(context.Background(), Options{Network: true, Only: []string{"L11"}})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(asked)
	if !slices.Equal(asked, []string{"mango-mangadex berserk", "mango-mangadex opm", "mango-weebcentral 01J"}) {
		t.Errorf("asked %q", asked)
	}
	if len(report.Findings) != 1 {
		t.Fatalf("findings %+v", report.Findings)
	}
	f := report.Findings[0]
	if f.Check != "L11" || f.Subject.ID != 3 || f.Severity != Warning || f.Message != "not on mango-mangadex any more (it may have been removed)" ||
		f.Key != "L11/manga/3/mango-mangadex/berserk" || f.Fix.Commands[0] != "mangal watch move 3 <provider>" ||
		f.Fix.Action == nil || f.Fix.Action.Kind != ActionHold || f.Fix.Action.Watch != 3 || f.Fix.Action.Mark != watch.MarkProvider {
		t.Errorf("L11 %+v", f)
	}
	if !slices.ContainsFunc(report.Errors, func(e string) bool {
		return strings.HasPrefix(e, "L11: manga 6 ") && strings.HasSuffix(e, "on mango-weebcentral: site down")
	}) {
		t.Errorf("errors %q", report.Errors)
	}

	// kept on offline runs while the source is current
	offline, err := c.Run(context.Background(), Options{Kept: report.Findings})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := find(offline, want{check: "L11", kind: "manga", id: 3}); !ok || offline.Network {
		t.Errorf("not kept: %+v", offline.Findings)
	}
	if _, ok := find(KeepNetwork(report, offline), want{check: "L11", kind: "manga", id: 3}); !ok {
		t.Error("KeepNetwork didn't keep it")
	}
	moved := slices.Clone(report.Findings)
	moved[0].Part = "mango-weebcentral/bk"
	if offline, _ := c.Run(context.Background(), Options{Kept: moved}); slices.ContainsFunc(offline.Findings, func(f Finding) bool { return f.Check == "L11" }) {
		t.Error("kept for a source that isn't current")
	}

	// finished: nothing is lost; a provider that can't look up by id is a note
	if err := c.Library.SetStatuses(map[int64]string{3: string(metadata.StatusFinished)}, now); err != nil {
		t.Fatal(err)
	}
	unsupported = true
	report, err = c.Run(context.Background(), Options{Network: true, Only: []string{"L11"}})
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := find(report, want{check: "L11", kind: "manga", id: 3}); !ok || f.Severity != Info || !strings.Contains(f.Message, "finished: nothing is lost") || f.Fix.Action != nil {
		t.Errorf("finished %+v", f)
	}
	if f, ok := find(report, want{check: "L11", kind: "provider"}); !ok || f.Subject.Name != "mango-weebcentral" || f.Message != "can't look mangas up by id: 1 library source not checked" {
		t.Errorf("unsupported %+v", f)
	}
	if _, err := c.Run(context.Background(), Options{Only: []string{"L11"}}); err == nil {
		t.Error("L11 ran without the network")
	}
}
