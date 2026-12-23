package library

import (
	"archive/zip"
	"errors"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/library/volfile"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"
)

// A chapter packed in a volume file reads as a file of its own, and comes out with the same
// pages and ComicInfo.xml.
func TestVolumeRoundTrip(t *testing.T) {
	root := t.TempDir()
	fsys := volfile.New(afero.NewOsFs())
	info := `<ComicInfo><Title>One</Title><Series>M &amp; N</Series><Number>1</Number><Manga>YesAndRightToLeft</Manga></ComicInfo>`
	var chapters []storage.Download
	var want [][][]byte
	for i, name := range []string{"[0001.0] One.cbz", "[0002.0] Two.cbz"} {
		p := filepath.Join(root, "M", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		f, err := os.Create(p)
		require.NoError(t, err)
		zw := zip.NewWriter(f)
		var data [][]byte
		for n := range 3 {
			img := pngPage(t, 8+i, 10+n, color.White, color.Black)
			// one stored, the others compressed: both are copied as they are
			w, err := zw.CreateHeader(&zip.FileHeader{Name: string(rune('a'+n)) + ".png", Method: []uint16{zip.Store, zip.Deflate, zip.Deflate}[n]})
			require.NoError(t, err)
			_, err = w.Write(img)
			require.NoError(t, err)
			data = append(data, img)
		}
		w, err := zw.Create("ComicInfo.xml")
		require.NoError(t, err)
		_, err = io.WriteString(w, info)
		require.NoError(t, err)
		require.NoError(t, zw.Close())
		require.NoError(t, f.Close())
		want = append(want, data)
		chapters = append(chapters, storage.Download{Path: p, Chapter: float32(i + 1), ChapterTitle: name[9:12], Format: "CBZ"})
	}
	cover := filepath.Join(root, "cover.png")
	require.NoError(t, os.WriteFile(cover, pngPage(t, 5, 5, color.White, color.White), 0o644))

	files := Files{FS: fsys, Root: root, Modes: Modes{Dir: 0o755, File: 0o644}}
	b := VolumeBuild{Volume: 1, Format: libmangal.FormatCBZ, Chapters: chapters, Covers: []string{cover}}
	staged, m, err := files.BuildVolume(t.Context(), NewTrashBatch(), filepath.Join(root, "M"), "M Vol. 1.cbz", b, nil)
	require.NoError(t, err)
	volume := filepath.Join(root, "M", "M Vol. 1.cbz")
	require.NoError(t, files.Place(t.Context(), staged, volume))

	whole, err := pages.Open(fsys, volume)
	require.NoError(t, err)
	require.Len(t, whole.Pages, 7, "the cover and both chapters")
	require.Equal(t, "00 Cover/0001.png", whole.Pages[0].Name)
	data, _, err := comicInfoData(fsys, storage.Download{Path: volume, Format: "CBZ"})
	require.NoError(t, err)
	require.Contains(t, string(data), "<Series>M &amp; N</Series>")
	require.Contains(t, string(data), `<Page Image="4" Bookmark="Chapter 2: Two"/>`)
	require.NotContains(t, string(data), "<Number>")

	for i, c := range m.Chapters {
		p := filepath.Join(volume, c.Name())
		require.True(t, IsPacked(p))
		require.Equal(t, filepath.Base(chapters[i].Path), ChapterName(p))
		h, err := HashFile(fsys, p)
		require.NoError(t, err)
		stat, err := fsys.Stat(p)
		require.NoError(t, err)
		require.Equal(t, h.Size, stat.Size())
		got, _, err := comicInfoData(fsys, storage.Download{Path: p, Format: "CBZ"})
		require.NoError(t, err)
		require.Equal(t, info, string(got))

		out := filepath.Join(root, "out", ChapterName(p))
		require.NoError(t, files.TakeOut(t.Context(), NewTrashBatch(), p, out))
		for _, from := range []string{p, out} {
			ch, err := pages.Open(fsys, from)
			require.NoError(t, err)
			require.Len(t, ch.Pages, 3)
			for n := range ch.Pages {
				r, _, err := ch.Read(n)
				require.NoError(t, err)
				page, err := io.ReadAll(r)
				require.NoError(t, err)
				require.NoError(t, r.Close())
				require.Equal(t, want[i][n], page)
			}
		}
		// the system's own zip reader takes the file written
		zr, err := zip.OpenReader(out)
		require.NoError(t, err)
		require.NoError(t, zr.Close())
	}
	_, err = fsys.Stat(filepath.Join(volume, "nope.cbz"))
	require.True(t, os.IsNotExist(err))
	require.True(t, errors.Is(fsys.Remove(filepath.Join(volume, m.Chapters[0].Name())), volfile.ErrPacked))
}
