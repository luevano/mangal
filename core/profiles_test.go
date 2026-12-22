package core

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/internal/fakeupscaler"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// profiles: global ones everyone's, a user's own only theirs, names unique per owner
func TestProcessingProfiles(t *testing.T) {
	c, _ := testCore(t)
	alice := WithHistoryUser(context.Background(), "alice")
	bob := WithHistoryUser(context.Background(), "bob")

	global, err := c.Versions.AddProfile(alice, ProcessingProfile{Name: "Split", Global: true, Processing: Processing{Split: true}})
	if err != nil || !global.Global || global.Owner != "" {
		t.Fatalf("global %+v %v", global, err)
	}
	mine, err := c.Versions.AddProfile(alice, ProcessingProfile{Name: "WebP", Processing: Processing{WebP: true, Quality: 80}})
	if err != nil || mine.Owner != "alice" {
		t.Fatalf("mine %+v %v", mine, err)
	}
	if _, err := c.Versions.AddProfile(alice, ProcessingProfile{Name: "webp", Processing: Processing{WebP: true}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a name taken (any case): %v", err)
	}
	if _, err := c.Versions.AddProfile(bob, ProcessingProfile{Name: "WebP", Processing: Processing{WebP: true}}); err != nil {
		t.Errorf("bob's own of the same name: %v", err)
	}
	if _, err := c.Versions.AddProfile(bob, ProcessingProfile{Name: "x", Processing: Processing{Profile: global.ID}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a profile of a profile: %v", err)
	}
	if _, err := c.Versions.AddProfile(bob, ProcessingProfile{Name: " ", Processing: Processing{}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("no name: %v", err)
	}

	list, err := c.Versions.Profiles(bob)
	if err != nil || len(list) != 2 || list[0].ID != global.ID || list[1].Owner != "bob" {
		t.Fatalf("bob's list %+v %v", list, err)
	}
	if _, err := c.Versions.SetProfile(bob, mine.ID, "Mine now", Processing{}, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob changes alice's: %v", err)
	}
	if err := c.Versions.RemoveProfile(bob, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob removes alice's: %v", err)
	}
	if _, err := c.Changes.Plan(bob, RepackReq{Manga: 1, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Profile: mine.ID}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob repacks with alice's: %v", err)
	}
	got, err := c.Versions.SetProfile(alice, mine.ID, "WebP 70", Processing{WebP: true, Quality: 70}, nil)
	if err != nil || got.Name != "WebP 70" || got.Processing.Quality != 70 {
		t.Errorf("set %+v %v", got, err)
	}
	if err := c.Versions.RemoveProfile(alice, mine.ID); err != nil {
		t.Errorf("remove: %v", err)
	}
	if list, _ := c.Versions.Profiles(alice); len(list) != 1 {
		t.Errorf("alice's list after %+v", list)
	}
}

// a manga's processing by a profile: resolved at download time (the profile's steps now),
// the profile kept while used, a profile that's gone failing loudly
func TestProfileInUse(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	writeTestCBZ(t, dl.Path, encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90))), encodePNG(t, image.NewGray(image.Rect(0, 0, 200, 80))))

	prof, err := c.Versions.AddProfile(ctx, ProcessingProfile{Name: "Split", Global: true, Processing: Processing{WebP: true}})
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.Versions.SetProcessing(ctx, m.ID, &Processing{Profile: prof.ID, Split: true})
	if err != nil || list.Processing == nil || *list.Processing != (Processing{Profile: prof.ID}) || !list.Effective.WebP || list.Profile != "Split" {
		t.Fatalf("set %+v %v", list, err)
	}
	// edited after: the manga gets the new steps
	if _, err := c.Versions.SetProfile(ctx, prof.ID, "Split", Processing{Split: true}, nil); err != nil {
		t.Fatal(err)
	}
	err = c.Versions.RemoveProfile(ctx, prof.ID)
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), `"Berserk"`) {
		t.Errorf("remove while used: %v", err)
	}
	if list, _ := c.Versions.Profiles(ctx); len(list[0].UsedBy) != 1 || list[0].UsedBy[0].Manga != m.ID {
		t.Errorf("used by %+v", list)
	}
	c.processDownloads(ctx, []string{dl.Path})
	versions, _ := c.Versions.List(ctx, m.ID)
	if len(versions.Versions) == 0 || versions.Versions[0].Kind != storage.VersionRepack || versions.Versions[0].Pages != 3 {
		t.Fatalf("not processed with the profile: %+v", versions.Versions)
	}

	// the server's default: a global one only, kept while it's the default
	if _, err := c.Config.Set(ctx, config.Download.Process.Profile.Key, "999"); !errors.Is(err, ErrInvalid) {
		t.Errorf("default to no profile: %v", err)
	}
	setConfig(t, config.Download.Process.Profile.Key, int(prof.ID))
	if info, err := c.Versions.ProcessingInfo(ctx); err != nil || !info.Default.Split || info.DefaultProfile != "Split" {
		t.Errorf("default %+v %v", info, err)
	}
	if _, err := c.Versions.SetProcessing(ctx, m.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Versions.RemoveProfile(ctx, prof.ID); err == nil || !strings.Contains(err.Error(), config.Download.Process.Profile.Key) {
		t.Errorf("remove the default: %v", err)
	}

	// gone (the default set past the check): processing fails, repacks refuse it
	setConfig(t, config.Download.Process.Profile.Key, 0)
	if err := c.Versions.RemoveProfile(ctx, prof.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.env.Storage.Library().SetProcessing(m.ID, `{"profile":`+strconv.FormatInt(prof.ID, 10)+`}`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.processing(m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a gone profile: %v", err)
	}
	if v, err := c.Versions.List(ctx, m.ID); err != nil || !v.ProfileDeleted || v.Profile != "" {
		t.Errorf("a gone profile shown %+v %v", v, err)
	}
	if _, err := c.Changes.Plan(ctx, RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Profile: prof.ID}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("repack with a gone profile: %v", err)
	}
	c.processDownloads(ctx, []string{dl.Path})
	notes, _ := c.notifications(c.user(ctx)).List(storage.NotificationsFilter{})
	if len(notes) == 0 || !strings.Contains(notes[0].Text, "is gone") {
		t.Errorf("no notification: %+v", notes)
	}
}

// a removed user's profiles stay, without an owner, for the mangas using them; only
// managers see them (others through the manga), and a manager gives them to someone
func TestOwnerlessProfiles(t *testing.T) {
	c, _ := testCore(t)
	for _, name := range []string{"alice", "bob"} {
		if err := c.env.Storage.Users().Add(storage.User{Name: name, Perms: []string{ScopeRead, ScopeProgress, ScopeManage}}); err != nil {
			t.Fatal(err)
		}
	}
	alice := WithHistoryUser(context.Background(), "alice")
	bob := WithHistoryUser(context.Background(), "bob")
	manager := WithProfileManager(bob)
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)

	prof, err := c.Versions.AddProfile(alice, ProcessingProfile{Name: "WebP", Processing: Processing{WebP: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Versions.SetProcessing(alice, m.ID, &Processing{Profile: prof.ID}); err != nil {
		t.Fatal(err)
	}
	if err := c.env.Storage.Users().Remove("Alice"); err != nil {
		t.Fatal(err)
	}

	// still used
	if p, err := c.processing(m.ID); err != nil || !p.WebP {
		t.Errorf("processing after the removal %+v %v", p, err)
	}
	if v, err := c.Versions.List(bob, m.ID); err != nil || v.Profile != "WebP" || !v.ProfileOwnerless || v.ProfileDeleted {
		t.Errorf("the manga's %+v %v", v, err)
	}
	// seen by the managers only; a new alice doesn't get it
	if list, _ := c.Versions.Profiles(bob); len(list) != 0 {
		t.Errorf("bob sees %+v", list)
	}
	if list, _ := c.Versions.Profiles(alice); len(list) != 0 {
		t.Errorf("a new alice sees %+v", list)
	}
	list, err := c.Versions.Profiles(manager)
	if err != nil || len(list) != 1 || !list[0].Ownerless || list[0].Global || list[0].Mine || len(list[0].UsedBy) != 1 {
		t.Fatalf("a manager sees %+v %v", list, err)
	}
	if _, err := c.Changes.Plan(bob, RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Profile: prof.ID}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob repacks with it: %v", err)
	}
	// renamed without an owner: clashes with no global one
	if _, err := c.Versions.AddProfile(manager, ProcessingProfile{Name: "Global WebP", Global: true, Processing: Processing{WebP: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Versions.SetProfile(manager, prof.ID, "Global WebP", Processing{WebP: true}, nil); err != nil {
		t.Errorf("rename: %v", err)
	}

	// given to someone: a manager's, to a user there is, a name they haven't
	if _, err := c.Versions.SetProfile(bob, prof.ID, "WebP", Processing{WebP: true}, new("bob")); !errors.Is(err, ErrNotFound) {
		t.Errorf("not a manager: %v", err)
	}
	if _, err := c.Versions.SetProfile(manager, prof.ID, "WebP", Processing{WebP: true}, new("carol")); !errors.Is(err, ErrInvalid) {
		t.Errorf("no such user: %v", err)
	}
	if _, err := c.Versions.AddProfile(bob, ProcessingProfile{Name: "webp", Processing: Processing{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Versions.SetProfile(manager, prof.ID, "WebP", Processing{WebP: true}, new("Bob")); !errors.Is(err, ErrInvalid) {
		t.Errorf("bob has the name: %v", err)
	}
	got, err := c.Versions.SetProfile(manager, prof.ID, "WebP 2", Processing{WebP: true}, new("Bob"))
	if err != nil || got.Owner != "bob" || got.Ownerless || got.Global {
		t.Fatalf("given to bob %+v %v", got, err)
	}
	if list, _ := c.Versions.Profiles(bob); len(list) != 3 || !slices.ContainsFunc(list, func(p ProcessingProfile) bool { return p.ID == prof.ID && p.Mine }) {
		t.Errorf("bob's list %+v", list)
	}
	got, err = c.Versions.SetProfile(manager, prof.ID, "WebP 2", Processing{WebP: true}, new(""))
	if err != nil || !got.Global || got.Owner != "" {
		t.Errorf("made global %+v %v", got, err)
	}
	if v, _ := c.Versions.List(bob, m.ID); v.ProfileOwnerless || v.Profile != "WebP 2" {
		t.Errorf("the manga's after %+v", v)
	}
}

// a version fetch's format and processing: the plan checks them, the fetched chapter is
// repacked into a version recording its steps, the unprocessed one kept per keep-original
func TestFetchProcessing(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	t.Setenv("PATH", t.TempDir())
	t.Cleanup(forgetUpscalers)
	CheckUpscalers()
	setConfig(t, config.Cache.Path.Key, t.TempDir())
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]

	plan := VersionFetchPlan{library: m, downloads: map[selector.Position]storage.Download{downloadPosition(dl): dl}}
	plan.options.Format, plan.Format = libmangal.FormatCBZ, "CBZ"
	up := &Processing{Upscale: &Upscale{Tool: "waifu2x"}, Format: "ZIP"}
	if err := c.planFetchProcessing(ctx, &plan, up); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "tools.waifu2x.path") {
		t.Errorf("no upscaler: %v", err)
	}
	program, _ := fakeupscaler.Program(t, "")
	setConfig(t, config.Tools.Waifu2x.Path.Key, program)
	pdf := plan
	pdf.options.Format = libmangal.FormatPDF
	if err := c.planFetchProcessing(ctx, &pdf, up); !errors.Is(err, ErrInvalid) {
		t.Errorf("processing a PDF: %v", err)
	}
	if err := c.planFetchProcessing(ctx, &plan, up); err != nil || plan.Processing == nil || plan.NoPages {
		t.Fatalf("plan %+v %v", plan.Processing, err)
	}
	if lines := plan.Lines(); !strings.Contains(strings.Join(lines, "\n"), "as CBZ, then repacked: upscaled 2x (waifu2x, noise 0), as ZIP") {
		t.Errorf("lines %q", lines)
	}

	fetch := func(keep bool) []storage.Version {
		t.Helper()
		keepOn := storage.KeepOriginalOff
		if keep {
			keepOn = storage.KeepOriginalOn
		}
		if _, err := c.Versions.SetKeepOriginal(ctx, m.ID, keepOn); err != nil {
			t.Fatal(err)
		}
		staging := library.VersionStaging(root)
		if err := os.MkdirAll(staging, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestCBZ(t, filepath.Join(staging, "1.cbz"), encodePNG(t, testArt(1)))
		plan.From.ID, plan.fill.Staging = "other", staging
		src := fillCh{mangadata.ChapterInfo{Number: dl.Chapter, URL: "https://x/1"}, fillVol{&fillManga{}}}
		results := client.Results{{Chapter: client.Fill{Manga: &fillManga{}}.Chapter(src, "", mangadata.VolumeInfo{Number: dl.Volume}), Down: &metadata.DownloadedChapter{Directory: staging, Filename: "1.cbz", Pages: 1}}}
		if n, err := c.keepFetched(ctx, plan, results); err != nil || n != 1 {
			t.Fatalf("kept %d %v", n, err)
		}
		list, _ := c.Versions.List(ctx, m.ID)
		var out []storage.Version
		for _, v := range list.Versions {
			if v.Kind == storage.VersionProvider {
				out = append(out, v)
			}
		}
		return out
	}
	got := fetch(false)
	if len(got) != 1 || got[0].Format != "ZIP" || len(got[0].Steps) == 0 || got[0].Provider != "other" || got[0].Active {
		t.Fatalf("processed version %+v", got)
	}
	if got = fetch(true); len(got) != 3 {
		t.Fatalf("with the original kept %+v", got)
	}
}

// a download's processing before it's queued: the library manga's, else the default
func TestDownloadProcessing(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	setConfig(t, config.Download.Process.WebP.Key, true)
	prof, err := c.Versions.AddProfile(ctx, ProcessingProfile{Name: "Split", Global: true, Processing: Processing{Split: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Versions.SetProcessing(ctx, m.ID, &Processing{Profile: prof.ID}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []storage.TrackKey{{Manga: m.ID}, {Provider: "p", MangaID: "b"}} {
		d, err := c.env.DownloadProcessing(key)
		if err != nil || d.Library != m.ID || !d.Processing.Split || d.Processing.WebP || d.Profile != "Split" || d.Format == "" {
			t.Errorf("%+v: %+v %v", key, d, err)
		}
	}
	d, err := c.env.DownloadProcessing(storage.TrackKey{Provider: "p", MangaID: "other"})
	if err != nil || d.Library != 0 || !d.Processing.WebP || d.Processing.Split || d.Profile != "" {
		t.Errorf("not in the library: %+v %v", d, err)
	}
}
