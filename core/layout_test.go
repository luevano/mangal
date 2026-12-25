package core

import (
	"context"
	"errors"
	"fmt"
	"github.com/spf13/afero"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	"github.com/stretchr/testify/require"
)

// tree is every file under the manga's folder, but the hidden ones of covers and versions.
func tree(t *testing.T, dir string) []string {
	var out []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() && rel == library.CoversDir {
			return filepath.SkipDir
		}
		if !d.IsDir() && !strings.HasPrefix(rel, ".mangal") {
			out = append(out, rel)
		}
		return nil
	}))
	return out
}

// A manga goes from any layout to any other with its chapters' pages, records and tags whole,
// and back with an undo.
func TestLayout(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3, 4, 5)
	dir := filepath.Join(root, "M")
	want := map[float32][]byte{}
	for _, d := range downloadsOf(t, c, m.ID) {
		page := encodePNG(t, testArt(uint64(d.Chapter)))
		writeTestCBZ(t, d.Path, page, page)
		want[d.Chapter] = page
	}
	_, err := c.Library.Scan(ctx, ScanOptions{})
	require.NoError(t, err)
	flat := tree(t, dir)

	check := func() {
		t.Helper()
		list := downloadsOf(t, c, m.ID)
		require.Len(t, list, 5)
		for _, d := range list {
			ch, err := pages.Open(c.env.FS, d.Path)
			require.NoError(t, err, d.Path)
			require.Len(t, ch.Pages, 2)
			r, _, err := ch.Read(1)
			require.NoError(t, err)
			data, err := io.ReadAll(r)
			r.Close()
			require.NoError(t, err)
			require.Equal(t, want[d.Chapter], data)
			h, err := library.HashFile(c.env.FS, d.Path)
			require.NoError(t, err)
			require.Equal(t, h.Hash, d.Hash, d.Path)
		}
	}
	tag := func(volume float32, numbers ...float32) {
		t.Helper()
		var refs []VolumeChapterRef
		for _, n := range numbers {
			refs = append(refs, VolumeChapterRef{Number: n})
		}
		_, err := c.Volumes.Tag(ctx, m.ID, refs, &volume)
		require.NoError(t, err)
	}
	apply := func(r LayoutReq) Plan {
		t.Helper()
		r.Mangas = []int64{m.ID}
		plan, err := c.Changes.Plan(ctx, r)
		require.NoError(t, err)
		require.Empty(t, plan.Blocked)
		require.False(t, plan.Nothing, "%v", plan.Lines)
		// the trash's batches are named by the second
		time.Sleep(time.Second)
		_, err = c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
		require.NoError(t, err)
		again, err := c.Changes.Plan(ctx, r)
		require.NoError(t, err)
		require.True(t, again.Nothing, "%v", again.Lines)
		check()
		return plan
	}
	nothing := func(r LayoutReq) {
		t.Helper()
		r.Mangas = []int64{m.ID}
		plan, err := c.Changes.Plan(ctx, r)
		require.NoError(t, err)
		require.True(t, plan.Nothing, "%v", plan.Lines)
	}
	folders, keep := &Layout{Kind: config.LayoutFolders}, &Layout{Kind: config.LayoutFiles, CoverFile: true}
	pack, flatten := &Layout{Kind: config.LayoutFiles, Pack: true}, &Layout{Kind: config.LayoutFlat}

	// a single volume waits for a second
	tag(1, 1, 2)
	nothing(LayoutReq{Layout: folders})
	tag(2, 3, 4)
	cover, err := c.Covers.Add(ctx, m.ID, encodePNG(t, testArt(40)), CoverUpload{Volume: 1})
	require.NoError(t, err)

	onDisk := func(want ...string) {
		t.Helper()
		list, err := c.Volumes.List(ctx, m.ID)
		require.NoError(t, err)
		var got []string
		for _, e := range list.Volumes {
			got = append(got, e.OnDisk)
		}
		require.Equal(t, want, got)
	}
	onDisk(VolumeSeparate, VolumeSeparate)
	_, err = c.Volumes.SetLayout(ctx, m.ID, keep)
	require.NoError(t, err)
	onDisk(VolumeReady, VolumeWaiting)
	_, err = c.Volumes.SetLayout(ctx, m.ID, nil)
	require.NoError(t, err)

	plan := apply(LayoutReq{Layout: folders})
	for _, mv := range plan.Detail.(LayoutDetail).Mangas[0].Moves {
		require.Equal(t, map[float32]float32{1: 1, 2: 1, 3: 2, 4: 2}[mv.Chapter], mv.Volume)
	}
	files := tree(t, dir)
	require.Len(t, slices.DeleteFunc(slices.Clone(files), func(p string) bool { return !strings.Contains(p, "/") }), 4, "%v", files)

	onDisk(VolumeInFolder, VolumeInFolder)

	// volume 2 is the last known: only 1 gets its file
	apply(LayoutReq{Layout: keep})
	files = tree(t, dir)
	require.Contains(t, files, "M Vol. 1.cbz")
	require.Contains(t, files, "M Vol. 1.png")
	require.NotContains(t, files, "M Vol. 2.cbz")
	onDisk(VolumeInFile, VolumeSeparate)
	list, err := c.Volumes.List(ctx, m.ID)
	require.NoError(t, err)
	require.Equal(t, cover.ID, list.Volumes[0].Cover)
	require.True(t, list.Volumes[0].Complete)

	apply(LayoutReq{Layout: pack, Incomplete: true})
	files = tree(t, dir)
	require.Len(t, files, 3, "%v", files) // two volumes and chapter 5
	for _, d := range downloadsOf(t, c, m.ID) {
		require.Equal(t, d.Chapter != 5, library.IsPacked(d.Path), d.Path)
	}
	// what can't be done to a packed chapter says so
	plan, err = c.Changes.Plan(ctx, DeleteReq{Manga: m.ID, Chapter: "1"})
	require.NoError(t, err)
	require.NotEmpty(t, plan.Blocked)

	// a chapter tagged elsewhere: both volumes are written again
	tag(1, 3)
	apply(LayoutReq{Layout: pack, Incomplete: true})
	list, err = c.Volumes.List(ctx, m.ID)
	require.NoError(t, err)
	require.Len(t, list.Volumes[0].Chapters, 3)

	// a scan finds nothing new, and with the records gone, everything again
	_, err = c.Library.Scan(ctx, ScanOptions{})
	require.NoError(t, err)
	check()
	require.Len(t, c.mustVolumeFiles(t, m.ID), 2)

	// taken out again, then every step undone; the tags stay
	apply(LayoutReq{Layout: flatten})
	require.Len(t, tree(t, dir), 5)
	undoLast(t, c)
	check()
	require.Len(t, tree(t, dir), 3)
	for range 4 {
		undoLast(t, c)
		check()
	}
	require.Equal(t, flat, tree(t, dir))
	list, err = c.Volumes.List(ctx, m.ID)
	require.NoError(t, err)
	require.Equal(t, storage.VolumeManual, list.Volumes[0].Chapters[2].Source)
	require.Equal(t, float32(3), list.Volumes[0].Chapters[2].Number)
}

func (c *Core) mustVolumeFiles(t *testing.T, manga int64) []storage.VolumeFile {
	list, err := c.env.Storage.Library().VolumeFiles(manga)
	require.NoError(t, err)
	return list
}

// With the database lost, a scan takes the packed volumes as they are.
func TestLayoutScanAdopts(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3)
	for _, d := range downloadsOf(t, c, m.ID) {
		writeTestCBZ(t, d.Path, encodePNG(t, testArt(uint64(d.Chapter))))
	}
	one, two := float32(1), float32(2)
	// its site has volumes, the files don't say them
	_, err := c.env.Storage.Data.Exec(`UPDATE downloads SET volume = 1`)
	require.NoError(t, err)
	_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 1}, {Number: 2}}, &one)
	require.NoError(t, err)
	_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 3}}, &two)
	require.NoError(t, err)
	for i, l := range []*Layout{{Kind: config.LayoutFiles, Pack: true}, {Kind: config.LayoutFiles}} {
		plan, err := c.Changes.Plan(ctx, LayoutReq{Mangas: []int64{m.ID}, Layout: l, Incomplete: true})
		require.NoError(t, err)
		_, err = c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
		require.NoError(t, err)

		other, otherRoot := testCore(t)
		require.NoError(t, os.CopyFS(filepath.Join(otherRoot, "M"), os.DirFS(filepath.Join(root, "M"))))
		_, err = other.Library.Scan(ctx, ScanOptions{})
		require.NoError(t, err)
		mangas, err := other.Library.Mangas(ctx, MangasOptions{})
		require.NoError(t, err)
		require.Len(t, mangas.Mangas, 1)
		found := downloadsOf(t, other, mangas.Mangas[0].ID)
		require.Len(t, found, 3, fmt.Sprint(i, found))
		require.Len(t, other.mustVolumeFiles(t, mangas.Mangas[0].ID), 2)
		for _, d := range found {
			require.Equal(t, i == 0, library.IsPacked(d.Path))
		}
	}
}

// A page is removed and a cover put in its place.
func TestRepackInsert(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "M", "p", "1", "M", 1)
	a, b, ad := encodePNG(t, testArt(1)), encodePNG(t, testArt(2)), encodePNG(t, testArt(3))
	writeTestCBZ(t, downloadsOf(t, c, m.ID)[0].Path, a, ad, b)
	in := encodePNG(t, testArt(9))
	cv, err := c.Covers.Add(ctx, m.ID, in, CoverUpload{Page: true})
	require.NoError(t, err)
	require.Equal(t, CoverPage, cv.Source)
	again, err := c.Covers.Add(ctx, m.ID, in, CoverUpload{})
	require.NoError(t, err)
	require.Equal(t, []any{cv.ID, CoverCustom}, []any{again.ID, again.Source})
	_, err = c.Changes.Plan(ctx, RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1", Insert: []RepackInsert{{Cover: 999}}}}})
	require.True(t, errors.Is(err, ErrNotFound), "%v", err)
	plan, err := c.Changes.Plan(ctx, RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1", Remove: []int{2}, Insert: []RepackInsert{{After: 2, Cover: cv.ID}, {After: 0, Cover: cv.ID}}}}})
	require.NoError(t, err)
	require.Empty(t, plan.Blocked)
	_, err = c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
	require.NoError(t, err)
	ch, err := pages.Open(c.env.FS, downloadsOf(t, c, m.ID)[0].Path)
	require.NoError(t, err)
	require.Len(t, ch.Pages, 4)
}

// Setting some chapters of a volume says what the lookup has in it too, and automatic goes back
// to what it said.
func TestPlanTag(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3, 4, 6)
	ref := func(numbers ...float32) []VolumeChapterRef {
		out := []VolumeChapterRef{}
		for _, n := range numbers {
			out = append(out, VolumeChapterRef{Number: n})
		}
		return out
	}
	seven := float32(7)
	plan, err := c.Volumes.PlanTag(ctx, m.ID, ref(1, 2, 3), &seven)
	require.NoError(t, err)
	require.True(t, plan.Checked.IsZero())
	require.Len(t, plan.Changes, 3)

	var found []storage.ChapterVolume
	for n := range 6 {
		found = append(found, storage.ChapterVolume{Number: float32(n + 1), Volume: float32(1 + n/5)})
	}
	require.NoError(t, c.env.Storage.Library().LookedUpVolumes(m.ID, "p", found, nil, time.Now()))
	plan, err = c.Volumes.PlanTag(ctx, m.ID, ref(1, 2, 3), &seven)
	require.NoError(t, err)
	require.Equal(t, ref(4, 5), plan.Together)
	require.Equal(t, ref(5), plan.Missing)
	require.Equal(t, VolumeTagChange{VolumeChapterRef: ref(1)[0], Title: plan.Changes[0].Title, From: 1, To: 7, Source: storage.VolumeManual}, plan.Changes[0])

	// as they are already: only what isn't there is worth saying
	one := float32(1)
	plan, err = c.Volumes.PlanTag(ctx, m.ID, ref(1, 2, 3), &one)
	require.NoError(t, err)
	require.Equal(t, 3, plan.Same)
	require.Empty(t, plan.Together)
	require.Equal(t, ref(5), plan.Missing)

	_, err = c.Volumes.Tag(ctx, m.ID, ref(1, 2), &seven)
	require.NoError(t, err)
	plan, err = c.Volumes.PlanTag(ctx, m.ID, ref(1, 2, 3), nil)
	require.NoError(t, err)
	require.Len(t, plan.Changes, 2)
	require.EqualValues(t, 1, plan.Changes[0].To)
	require.Equal(t, "p", plan.Changes[0].Source)
	list, err := c.Volumes.Tag(ctx, m.ID, ref(1, 2), nil)
	require.NoError(t, err)
	require.Len(t, list.Volumes[0].Chapters, 4)
}

// A volume made by hand has the pages it was asked with, the chapters' files keep theirs, the
// layout leaves it alone and making it again does the same.
func TestVolumeMake(t *testing.T) {
	for _, pack := range []bool{false, true} {
		t.Run(fmt.Sprintf("pack %v", pack), func(t *testing.T) {
			c, root := testCore(t)
			ctx := context.Background()
			m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3)
			for _, d := range downloadsOf(t, c, m.ID) {
				n := uint64(d.Chapter) * 10
				writeTestCBZ(t, d.Path, encodePNG(t, testArt(n)), encodePNG(t, testArt(n+1)), encodePNG(t, testArt(n+2)))
			}
			_, err := c.Library.Scan(ctx, ScanOptions{})
			require.NoError(t, err)
			volume := float32(1)
			_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 1}, {Number: 2}}, &volume)
			require.NoError(t, err)
			extra, err := c.Covers.Add(ctx, m.ID, encodePNG(t, testArt(40)), CoverUpload{})
			require.NoError(t, err)
			front, err := c.Covers.Add(ctx, m.ID, encodePNG(t, testArt(41)), CoverUpload{Volume: 1})
			require.NoError(t, err)
			apply := func(r LayoutReq) {
				t.Helper()
				r.Mangas = []int64{m.ID}
				plan, err := c.Changes.Plan(ctx, r)
				require.NoError(t, err)
				require.Empty(t, plan.Blocked)
				require.False(t, plan.Nothing)
				time.Sleep(time.Second)
				_, err = c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
				require.NoError(t, err)
			}
			count := func(p string) int {
				t.Helper()
				ch, err := pages.Open(c.env.FS, p)
				require.NoError(t, err)
				return len(ch.Pages)
			}
			before := map[float32]string{}
			for _, d := range downloadsOf(t, c, m.ID) {
				before[d.Chapter] = c.rel(d.Path)
			}
			mk := &VolumeMake{Pack: pack, Covers: []int64{front.ID, extra.ID}, Process: &Processing{WebP: true, Quality: 50}, ProcessCovers: true,
				Chapters: []RepackChapter{{Path: before[1], Remove: []int{2, 3}, Insert: []RepackInsert{{After: 0, Cover: extra.ID}, {After: 1, Cover: extra.ID}}}, {Path: before[2], Remove: []int{1}}}}
			apply(LayoutReq{Volumes: []float32{1}, Make: mk})

			file := filepath.Join(root, "M", "M Vol. 1.cbz")
			require.Equal(t, 2+3+2, count(file)) // covers, chapter 1 (1 of 3, two added), chapter 2 (2 of 3)
			for _, d := range downloadsOf(t, c, m.ID) {
				want := 3
				if pack {
					want = map[float32]int{1: 3, 2: 2, 3: 3}[d.Chapter]
				}
				require.Equal(t, want, count(d.Path), d.Path)
				require.Equal(t, pack && d.Chapter != 3, library.IsPacked(d.Path))
			}
			stale := func() bool {
				t.Helper()
				list, err := c.Volumes.List(ctx, m.ID)
				require.NoError(t, err)
				require.NotNil(t, list.Volumes[0].Make)
				return list.Volumes[0].Stale
			}
			require.False(t, stale())
			for _, l := range []*Layout{{Kind: config.LayoutFlat}, {Kind: config.LayoutFiles}, nil} {
				plan, err := c.Changes.Plan(ctx, LayoutReq{Mangas: []int64{m.ID}, Layout: l, Incomplete: true})
				require.NoError(t, err)
				require.True(t, plan.Nothing, "%v", plan.Lines)
			}

			// a chapter joins it: made again the same way, once
			_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 3}}, &volume)
			require.NoError(t, err)
			require.True(t, stale())
			apply(LayoutReq{Volumes: []float32{1}})
			require.Equal(t, 2+3+2+3, count(file))
			require.False(t, stale())

			// taken apart when asked for
			apply(LayoutReq{Layout: &Layout{Kind: config.LayoutFlat}, Volumes: []float32{1}})
			require.Empty(t, c.mustVolumeFiles(t, m.ID))
			require.Len(t, downloadsOf(t, c, m.ID), 3)
		})
	}
}

// A packed chapter moved to another volume comes out of its old volume's file, whichever
// volumes are made.
func TestLayoutRetagged(t *testing.T) {
	for name, tc := range map[string]struct {
		to  float32
		req LayoutReq
	}{
		"other volume, only the old one updated": {2, LayoutReq{Volumes: []float32{1}, Incomplete: true}},
		"no volume, only the old one updated":    {0, LayoutReq{Volumes: []float32{1}, Incomplete: true}},
		"no volume, the old one taken apart":     {0, LayoutReq{Volumes: []float32{1}, Layout: &Layout{Kind: config.LayoutFlat}}},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := testCore(t)
			ctx := context.Background()
			m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3)
			for _, d := range downloadsOf(t, c, m.ID) {
				writeTestCBZ(t, d.Path, encodePNG(t, testArt(uint64(d.Chapter))))
			}
			one, two := float32(1), float32(2)
			_, err := c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 1}, {Number: 2}}, &one)
			require.NoError(t, err)
			_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 3}}, &two)
			require.NoError(t, err)
			apply := func(req LayoutReq) {
				req.Mangas = []int64{m.ID}
				plan, err := c.Changes.Plan(ctx, req)
				require.NoError(t, err)
				_, err = c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
				require.NoError(t, err)
			}
			apply(LayoutReq{Layout: &Layout{Kind: config.LayoutFiles, Pack: true}, Save: true, Incomplete: true})
			_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 2}}, &tc.to)
			require.NoError(t, err)
			apply(tc.req)
			for _, d := range downloadsOf(t, c, m.ID) {
				ch, err := pages.Open(c.env.FS, d.Path)
				require.NoError(t, err, "chapter %v", d.Chapter)
				require.Len(t, ch.Pages, 1)
			}
		})
	}
}

// fullDrive has the trash on another drive than the library, which gets full.
type fullDrive struct {
	afero.Fs
	full bool
}

func (f *fullDrive) Rename(from, to string) error {
	trash := func(p string) bool { return strings.Contains(p, library.TrashDir) }
	if trash(from) != trash(to) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
	}
	return f.Fs.Rename(from, to)
}

func (f *fullDrive) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if f.full && flag&os.O_CREATE != 0 && !strings.Contains(name, library.TrashDir) {
		return nil, &os.PathError{Op: "open", Path: name, Err: syscall.ENOSPC}
	}
	return f.Fs.OpenFile(name, flag, perm)
}

// The old volume file stays until the new one is on its drive.
func TestLayoutOtherDrive(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	drive := &fullDrive{Fs: c.env.FS}
	c.env.FS = afero.Afero{Fs: drive}
	c, err := New(ctx, c.env)
	require.NoError(t, err)
	m := addManga(t, c, "M", "p", "1", "M", 1, 2)
	for _, d := range downloadsOf(t, c, m.ID) {
		writeTestCBZ(t, d.Path, encodePNG(t, testArt(uint64(d.Chapter))))
	}
	one := float32(1)
	_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 1}, {Number: 2}}, &one)
	require.NoError(t, err)
	apply := func() error {
		plan, err := c.Changes.Plan(ctx, LayoutReq{Mangas: []int64{m.ID}, Layout: &Layout{Kind: config.LayoutFiles, Pack: true}, Incomplete: true})
		require.NoError(t, err)
		_, err = c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
		return err
	}
	require.NoError(t, apply())
	require.NoError(t, c.env.Storage.Library().SetVolume(m.ID, storage.VolumeInfo{Number: 1, Title: "New"}))
	drive.full = true
	require.ErrorIs(t, apply(), syscall.ENOSPC)
	for _, d := range downloadsOf(t, c, m.ID) {
		_, err := pages.Open(c.env.FS, d.Path)
		require.NoError(t, err, "chapter %v", d.Chapter)
	}
}

// What a volume lookup goes by to update the files on its own: only an automatic layout, and
// only with something to do.
func TestLayoutDue(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3)
	for _, d := range downloadsOf(t, c, m.ID) {
		writeTestCBZ(t, d.Path, encodePNG(t, testArt(uint64(d.Chapter))))
	}
	for v, refs := range map[float32][]VolumeChapterRef{1: {{Number: 1}, {Number: 2}}, 2: {{Number: 3}}} {
		_, err := c.Volumes.Tag(ctx, m.ID, refs, &v)
		require.NoError(t, err)
	}
	due := func(auto bool) bool {
		t.Helper()
		require.NoError(t, c.setLayout(m.ID, &Layout{Kind: config.LayoutFiles, Auto: auto}))
		_, due, err := c.layoutDue(ctx, m.ID)
		require.NoError(t, err)
		return due
	}
	require.False(t, due(false))
	require.True(t, due(true))
	c.layoutAfterDownload(ctx, []int64{m.ID})
	require.False(t, due(true))
}
