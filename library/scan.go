package library

import (
	"archive/zip"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/library/volfile"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/meta"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// ScanResult is what a scan changed in the library.
type ScanResult struct {
	// Added, Moved and Removed are recorded chapter files; Gone the recorded ones whose
	// file is gone but are kept for their other versions (Download.Gone).
	Added, Moved, Removed, Gone int
	// Relocated are manga folders found somewhere else, New are folders added to the library.
	Relocated, New int
	// Missing are library mangas whose folder wasn't found.
	Missing []storage.Manga
	// Unrecognized are files that look like chapters but have no chapter number.
	Unrecognized []string
	// Sources are the sources found for mangas without any (Library.BackfillSources).
	Sources storage.Backfill
	// Hashed are the recorded files whose content hash was read (new, or changed size or
	// time); Changed the ones whose content changed since it was last read.
	Hashed  int
	Changed []string
}

func (r *ScanResult) add(o ScanResult) {
	r.Added += o.Added
	r.Moved += o.Moved
	r.Removed += o.Removed
	r.Gone += o.Gone
	r.Relocated += o.Relocated
	r.New += o.New
	r.Missing = append(r.Missing, o.Missing...)
	r.Unrecognized = append(r.Unrecognized, o.Unrecognized...)
	r.Hashed += o.Hashed
	r.Changed = append(r.Changed, o.Changed...)
}

// Scanner reconciles the library with the files: the files are the truth.
type Scanner struct {
	FS      afero.Fs
	Library storage.Library
}

// ScanManga reconciles a library manga with its folder. A missing folder is looked for
// under root (the download directory, and its provider directories when providerDirs),
// recorded files that are gone are looked for in the folder before being forgotten, and
// chapter files nobody recorded are added.
func (s Scanner) ScanManga(ctx context.Context, m storage.Manga, root string, providerDirs bool) (ScanResult, error) {
	return s.scanManga(ctx, m, root, providerDirs, &markedCache{})
}

// markedCache keeps the marked folders under root for a whole scan, read when first needed.
type markedCache struct {
	folders []mangaFolder
	read    bool
}

func (s Scanner) marked(c *markedCache, root string, providerDirs bool) ([]mangaFolder, error) {
	if c.read {
		return c.folders, nil
	}
	folders, err := markedDirs(s.FS, root, providerDirs)
	if err != nil {
		return nil, err
	}
	c.folders, c.read = folders, true
	return folders, nil
}

// scanManga is ScanManga, its steps reported to the ctx (not within a whole scan, which
// counts the mangas: quiet).
func (s Scanner) scanManga(ctx context.Context, m storage.Manga, root string, providerDirs bool, marked *markedCache) (ScanResult, error) {
	var res ScanResult
	folder := m.Path()
	exists, err := afero.DirExists(s.FS, folder)
	if err != nil {
		return res, err
	}
	if !exists && m.State == storage.StateAdded {
		// its folder is only planned: made by its first download
		return res, nil
	}
	if !exists {
		report(ctx, Progress{Message: "looking for its folder", Item: m.Title})
		found, ok, err := s.locate(m, root, providerDirs, marked)
		if err != nil {
			return res, err
		}
		if !ok {
			res.Missing = append(res.Missing, m)
			return res, nil
		}
		if err := s.Library.Moved(folder, found); err != nil {
			return res, err
		}
		res.Relocated++
		folder = found
		m.Parent, m.Dir = filepath.Dir(found), filepath.Base(found)
	}

	if m.Dir != "" {
		if err := s.readIDs(m); err != nil {
			return res, err
		}
	}

	recorded, err := s.Library.Downloads(m.ID)
	if err != nil {
		return res, err
	}
	known := map[string]bool{}
	for _, dl := range recorded {
		known[dl.Path] = true
	}
	// without its own folder the chapters share it with other mangas, only check what's recorded
	var files []chapterFile
	if m.Dir != "" {
		report(ctx, Progress{Message: "reading the chapter files", Item: m.Title})
		if err := s.markVolumeFiles(m, known); err != nil {
			return res, err
		}
		if files, err = s.chapterFiles(folder, known); err != nil {
			return res, err
		}
		if files, err = s.adoptVolumes(m, files, known); err != nil {
			return res, err
		}
	}

	for i, dl := range recorded {
		report(ctx, Progress{Message: "checking the recorded chapters", Done: i + 1, Total: len(recorded), Item: m.Title})
		info, err := s.FS.Stat(dl.Path)
		if err == nil {
			if !dl.Gone.IsZero() {
				if err := s.Library.SetGone(dl.Path, time.Time{}); err != nil {
					return res, err
				}
			}
			if err := s.refreshHash(dl, &res); err != nil {
				return res, err
			}
			if err := s.refreshPageFormat(dl, dl.Path, info.ModTime()); err != nil {
				return res, err
			}
			continue
		}
		if !os.IsNotExist(err) {
			return res, err
		}
		if f, ok := movedTo(files, known, dl, storage.ApartNumbers(recorded)[dl.Chapter]); ok {
			if err := s.Library.SetDownloadPath(dl.Path, f.path); err != nil {
				return res, err
			}
			if err := s.refreshPageFormat(dl, f.path, f.modTime); err != nil {
				return res, err
			}
			if !dl.Gone.IsZero() {
				if err := s.Library.SetGone(f.path, time.Time{}); err != nil {
					return res, err
				}
			}
			known[f.path] = true
			res.Moved++
			continue
		}
		// a chapter with other versions stays: one of them takes over (health L15)
		if keep, err := s.hasVersions(folder, dl.Path); err != nil || keep {
			if err != nil {
				return res, err
			}
			if dl.Gone.IsZero() {
				if err := s.Library.SetGone(dl.Path, time.Now()); err != nil {
					return res, err
				}
			}
			res.Gone++
			continue
		}
		if err := s.Library.RemoveDownload(dl.Path); err != nil {
			return res, err
		}
		res.Removed++
	}

	src := s.sourceOf(m, folder, root, providerDirs)
	provider, mangaID := src.Provider, src.MangaID
	// the .libmangal.json knows the url of a source recorded without one
	if src.URL != "" && slices.ContainsFunc(m.Sources, func(s storage.Source) bool {
		return s.Provider == provider && s.MangaID == mangaID && s.URL == ""
	}) {
		if err := s.Library.SetSourceURL(provider, mangaID, src.URL); err != nil {
			return res, err
		}
	}
	if slices.ContainsFunc(files, func(f chapterFile) bool { return !known[f.path] && f.hasNumber }) {
		report(ctx, Progress{Message: "adding the new chapters", Item: m.Title})
	}
	// numbers that restart each volume, by the library or the files' volumes: their new
	// files are kept apart. The plain named go first, they're their number's first chapter
	apart := apartFiles(recorded, files, known)
	slices.SortStableFunc(files, func(a, b chapterFile) int {
		return cmp.Or(cmp.Compare(a.suffixed(), b.suffixed()), cmp.Compare(a.volume, b.volume))
	})
	for _, f := range files {
		if known[f.path] || f.manifest != nil {
			continue
		}
		if !f.hasNumber {
			res.Unrecognized = append(res.Unrecognized, f.path)
			continue
		}
		dl := storage.Download{
			Path: f.path, Provider: provider, MangaID: mangaID, MangaTitle: m.Title,
			Chapter: f.number, ChapterTitle: f.title, ChapterURL: f.url,
			Format: f.format.String(), Pages: f.pages, Downloaded: f.modTime,
			PageFormat: s.pageFormat(f.path), PageFormatMTime: f.modTime.Unix(),
			Writer: meta.AppName + " " + meta.Version, Recorded: storage.RecordedScan,
		}
		if apart[f.number] {
			dl.Volume, dl.ByVolume = f.volume, true
		}
		if h, err := HashFile(s.FS, f.path); err == nil {
			dl.Hash, dl.Size, dl.MTime = h.Hash, h.Size, h.MTime
			res.Hashed++
		}
		// its Notes line says where it's from (a fill: another provider's manga)
		if o := f.origin; o.Provider != "" {
			dl.Provider, dl.MangaID, dl.ChapterURL = o.Provider, o.MangaID, cmp.Or(o.ChapterURL, dl.ChapterURL)
		}
		if o := f.origin; o.TitleProvider != "" {
			dl.TitleProvider, dl.TitleMangaID, dl.TitleChanged = o.TitleProvider, o.TitleMangaID, f.modTime
		}
		err := s.Library.RecordFill(m.Parent, m.Dir, storage.Source{Provider: provider, MangaID: mangaID, Title: m.Title, URL: src.URL}, dl)
		if err != nil {
			return res, err
		}
		res.Added++
	}
	return res, nil
}

// hasVersions is true when the download has a version not in use whose file is in the
// manga folder's VersionsDir.
func (s Scanner) hasVersions(folder, download string) (bool, error) {
	list, err := s.Library.DownloadVersions(download)
	if err != nil {
		return false, err
	}
	for _, v := range list {
		if v.File == "" {
			continue
		}
		if ok, err := afero.Exists(s.FS, VersionPath(folder, v)); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// refreshHash reads the content hash of the recorded chapter file when it has none, or
// its size or time changed: a changed content is marked (Download.Changed) and its pages
// read again.
func (s Scanner) refreshHash(dl storage.Download, res *ScanResult) error {
	now, _, err := StatFile(s.FS, dl.Path)
	if err != nil {
		return err
	}
	if (FileHash{Hash: dl.Hash, Size: dl.Size, MTime: dl.MTime}).Same(now.Size, now.MTime) {
		return nil
	}
	h, err := HashFile(s.FS, dl.Path)
	if err != nil {
		return err
	}
	res.Hashed++
	var changed time.Time
	if dl.Hash != "" && dl.Hash != h.Hash {
		changed = time.Now()
		res.Changed = append(res.Changed, dl.Path)
		if err := s.Library.SetPageFormat(dl.Path, s.pageFormat(dl.Path), h.MTime); err != nil {
			return err
		}
	}
	return s.Library.SetHash(dl.Path, h.Hash, h.Size, h.MTime, changed)
}

// refreshPageFormat reads what the pages of the recorded chapter at path are, if it
// hasn't since its file last changed.
func (s Scanner) refreshPageFormat(dl storage.Download, path string, modTime time.Time) error {
	if dl.PageFormatMTime == modTime.Unix() {
		return nil
	}
	return s.Library.SetPageFormat(path, s.pageFormat(path), modTime.Unix())
}

// pageFormat is what the pages of the chapter at path are, empty if it can't be read (logged,
// and not tried again until the file changes).
func (s Scanner) pageFormat(path string) string {
	format, err := pages.PageFormat(s.FS, path)
	if err != nil {
		log.Warn("scan %s: %s", path, err)
	}
	return format
}

// Scan reconciles the whole library with the files under root, and adds the manga
// folders that aren't in it yet: with a .libmangal.json, or else any folder with chapters
// (under the provider directories when providerDirs), guessed by guessInfo.
func (s Scanner) Scan(root string, providerDirs bool) (ScanResult, error) {
	return s.ScanContext(context.Background(), root, providerDirs)
}

// ScanContext is Scan, stopped when ctx is done.
func (s Scanner) ScanContext(ctx context.Context, root string, providerDirs bool) (ScanResult, error) {
	var res ScanResult
	mangas, err := s.Library.Mangas()
	if err != nil {
		return res, err
	}
	marked := &markedCache{}
	quiet := progress.WithReporter(ctx, nil)
	for i, m := range mangas {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		report(ctx, Progress{Message: "scanning library", Done: i + 1, Total: len(mangas), Item: m.Title})
		r, err := s.scanManga(quiet, m, root, providerDirs, marked)
		if err != nil {
			return res, err
		}
		res.add(r)
	}

	report(ctx, Progress{Message: "looking for new manga folders"})
	folders, err := walkMangaDirs(s.FS, root, providerDirs)
	if err != nil {
		return res, err
	}
	for i, folder := range folders {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		parent, dir := filepath.Dir(folder.path), filepath.Base(folder.path)
		report(ctx, Progress{Message: "looking for new manga folders", Done: i + 1, Total: len(folders), Item: dir})
		if _, ok, err := s.Library.MangaByFolder(parent, dir); err != nil || ok {
			if err != nil {
				return res, err
			}
			continue
		}
		info := folder.info
		if !folder.marked {
			if s.holdsMangas(folder.path) {
				continue
			}
			files, err := s.chapterFiles(folder.path, nil)
			if err != nil {
				return res, err
			}
			if len(files) == 0 {
				continue
			}
			info = s.guessInfo(folder.path, files)
		}
		if err := s.Library.RememberMangaDir(parent, dir, info); err != nil {
			return res, err
		}
		m, _, err := s.Library.MangaByFolder(parent, dir)
		if err != nil {
			return res, err
		}
		r, err := s.scanManga(quiet, m, root, providerDirs, marked)
		if err != nil {
			return res, err
		}
		res.add(r)
		res.New++
	}
	sources, err := s.Library.BackfillSources()
	if err != nil {
		return res, err
	}
	res.Sources = sources
	return res, nil
}

// OtherRoot is an existing directory (other than root) with the missing mangas' folders,
// e.g. the previous download path, empty if none.
func OtherRoot(fsys afero.Fs, missing []storage.Manga, root string, providerDirs bool) string {
	for _, m := range missing {
		dir := m.Parent
		if providerDirs {
			dir = filepath.Dir(dir)
		}
		if dir == filepath.Clean(root) {
			continue
		}
		if exists, _ := afero.DirExists(fsys, dir); exists {
			return dir
		}
	}
	return ""
}

// movedTo is an unrecorded file that's the recorded download moved: same name, or the
// same chapter number and format. apart: its number restarts each volume, so never a file
// of another volume.
func movedTo(files []chapterFile, known map[string]bool, dl storage.Download, apart bool) (chapterFile, bool) {
	other := func(f chapterFile) bool { return apart && f.volume != 0 && f.volume != dl.Volume }
	for _, f := range files {
		if !known[f.path] && !other(f) && filepath.Base(f.path) == filepath.Base(dl.Path) {
			return f, true
		}
	}
	for _, f := range files {
		if !known[f.path] && !other(f) && f.hasNumber && f.number == dl.Chapter && f.format.String() == dl.Format {
			return f, true
		}
	}
	return chapterFile{}, false
}

// readIDs adds the metadata ids of the folder's .libmangal.json, then of its name's tags,
// of sources the library manga has none of (a tag: no own id nor binding; the
// .libmangal.json: no binding): one written elsewhere (another machine, an older library)
// may have more; an id it has of a known source is left to library bind. The database is
// what links the manga, these files are read back only here.
func (s Scanner) readIDs(m storage.Manga) error {
	var ids []metadata.ID
	// none or broken, as for the rest of the scan
	if info, err := libmangal.ReadMangaDirInfo(s.FS, m.Path()); err == nil {
		ids = info.MetadataIDs
	}
	for _, id := range tagIDs(m.Dir) {
		if !slices.ContainsFunc(m.MetadataIDs, func(o metadata.ID) bool { return o.Code == id.Code }) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	known, err := storage.Bindings{DB: s.Library.DB}.OfLibraryManga(m.ID)
	if err != nil {
		return err
	}
	var add []metadata.ID
	for _, id := range ids {
		if id.Source == metadata.IDSourceProvider || id.Raw == "" || slices.ContainsFunc(known, func(b storage.Binding) bool { return b.Source == id.Code }) ||
			slices.ContainsFunc(add, func(o metadata.ID) bool { return o.Code == id.Code }) {
			continue
		}
		add = append(add, id)
	}
	if len(add) == 0 {
		return nil
	}
	return s.Library.AddMetadataIDs(m.ID, add)
}

// locate finds the folder of a library manga under root by its .libmangal.json: same
// source, or else a shared metadata id (not another library manga's folder).
func (s Scanner) locate(m storage.Manga, root string, providerDirs bool, marked *markedCache) (string, bool, error) {
	folders, err := s.marked(marked, root, providerDirs)
	if err != nil {
		return "", false, err
	}
	for _, f := range folders {
		for _, src := range m.Sources {
			if f.info.Provider == src.Provider && f.info.Manga.ID == src.MangaID {
				return f.path, true, nil
			}
		}
	}
	for _, f := range folders {
		if _, taken, err := s.Library.MangaByFolder(filepath.Dir(f.path), filepath.Base(f.path)); err != nil || taken {
			if err != nil {
				return "", false, err
			}
			continue
		}
		for _, id := range f.info.MetadataIDs {
			if slices.ContainsFunc(m.MetadataIDs, func(other metadata.ID) bool { return other.Source == id.Source && other.Raw == id.Raw }) {
				return f.path, true, nil
			}
		}
	}
	return "", false, nil
}

type chapterFile struct {
	path      string
	format    libmangal.Format
	hasNumber bool
	number    float32
	title     string
	series    string
	url       string
	origin    Origin
	pages     int
	modTime   time.Time
	// volume is what the file's name, folder or ComicInfo.xml say, 0 for none
	volume float32
	// manifest is a volume file's: its chapters are inside
	manifest *volfile.Manifest
	// kept is a file of ChaptersDir
	kept bool
}

var (
	// libmangal.VolumeFilename's, the name of a chapter whose number restarts each volume
	suffixVolume = regexp.MustCompile(`\(Vol\. (\d+(?:\.\d+)?)\)(?:\.[a-zA-Z0-9]+)?$`)
	// a volume folder ("Vol. 1.0")
	folderVolume = regexp.MustCompile(`(?i)^vol(?:ume|\.)?\s*(\d+(?:\.\d+)?)$`)
)

// suffixed is 1 for a file named with its volume (another chapter holds the plain name).
func (f chapterFile) suffixed() int {
	if suffixVolume.MatchString(filepath.Base(f.path)) {
		return 1
	}
	return 0
}

// fileVolume is the volume the chapter file's name or folder say, else what info (its
// ComicInfo.xml's) does.
func fileVolume(path string, info float32) float32 {
	for _, m := range [][]string{suffixVolume.FindStringSubmatch(filepath.Base(path)), folderVolume.FindStringSubmatch(filepath.Base(filepath.Dir(path)))} {
		if m != nil {
			if v, err := strconv.ParseFloat(m[1], 32); err == nil {
				return float32(v)
			}
		}
	}
	return info
}

// apartFiles are the numbers whose new files are kept apart by volume: the library keeps
// them so, a new file is named with its volume, or two files of a format are of two volumes.
func apartFiles(downloads []storage.Download, files []chapterFile, known map[string]bool) map[float32]bool {
	apart := storage.ApartNumbers(downloads)
	type key struct {
		number float32
		format string
	}
	volumes := map[key]float32{}
	add := func(k key, v float32) {
		if v == 0 {
			return
		}
		if had, ok := volumes[k]; ok && had != v {
			apart[k.number] = true
		}
		volumes[k] = v
	}
	fresh := map[float32]bool{}
	for _, f := range files {
		if !known[f.path] && f.hasNumber {
			fresh[f.number] = true
			if f.suffixed() == 1 {
				apart[f.number] = true
			}
			add(key{f.number, f.format.String()}, f.volume)
		}
	}
	// a recorded file counts against the new ones only: a corrected volume stays one chapter
	for _, d := range downloads {
		if fresh[d.Chapter] {
			add(key{d.Chapter, d.Format}, d.Volume)
		}
	}
	return apart
}

var (
	imageExts = []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif"}
	// the default chapter name template is "[%06.1f] title"
	bracketNumber = regexp.MustCompile(`\[(\d+(?:\.\d+)?)\]`)
	chapterNumber = regexp.MustCompile(`(?i)\bch(?:apter|\.)?\s*(\d+(?:\.\d+)?)`)
	notChapters   = append([]string{metadata.FilenameSeriesJSON, metadata.FilenameBannerJPG}, CoverFiles...)
)

// chapterFiles finds the chapter files of a manga folder (and its volume folders). The
// known ones aren't opened: a scan of a large library doesn't read every archive again.
func (s Scanner) chapterFiles(folder string, known map[string]bool) ([]chapterFile, error) {
	var files []chapterFile
	err := s.walkChapters(folder, 0, &files, known)
	if err != nil {
		return nil, err
	}
	// the chapters of its volume files
	kept := filepath.Join(folder, ChaptersDir)
	if ok, err := afero.DirExists(s.FS, kept); err != nil || !ok {
		return files, err
	}
	n := len(files)
	if err := s.walkChapters(kept, 1, &files, known); err != nil {
		return nil, err
	}
	for i := range files[n:] {
		files[n+i].kept = true
	}
	return files, nil
}

// markVolumeFiles counts the manga's volume files as known, so none is taken for a chapter,
// and forgets those gone.
func (s Scanner) markVolumeFiles(m storage.Manga, known map[string]bool) error {
	list, err := s.Library.VolumeFiles(m.ID)
	if err != nil {
		return err
	}
	for _, v := range list {
		p := filepath.Join(m.Path(), v.File)
		if ok, err := afero.Exists(s.FS, p); err != nil {
			return err
		} else if !ok {
			if err := s.Library.RemoveVolumeFile(m.ID, v.Volume); err != nil {
				return err
			}
			continue
		}
		known[p] = true
	}
	return nil
}

// volumeStem is the name of a volume file that can't say it is one (an EPUB, a PDF).
var volumeStem = regexp.MustCompile(`Vol\. (\d+(?:\.\d+)?)$`)

// adoptVolumes records the volume files found that weren't (a lost database, a renamed
// file), with the chapters only in them as files.
func (s Scanner) adoptVolumes(m storage.Manga, files []chapterFile, known map[string]bool) ([]chapterFile, error) {
	type key struct{ number, volume float32 }
	kept := map[key]bool{}
	// noVolume are the kept files that don't say their volume, volumes how many a number is in
	noVolume, volumes := map[float32]bool{}, map[float32]int{}
	hasKept := false
	for _, f := range files {
		if f.manifest != nil {
			for _, c := range f.manifest.Chapters {
				volumes[c.Number]++
			}
		} else if f.hasNumber && f.volume == 0 {
			noVolume[f.number] = true
		}
		if f.manifest == nil && f.hasNumber {
			kept[key{f.number, f.volume}], kept[key{f.number, 0}] = true, true
		}
		hasKept = hasKept || f.kept
	}
	for p := range known {
		hasKept = hasKept || filepath.Base(filepath.Dir(p)) == ChaptersDir
	}
	var out []chapterFile
	for _, f := range files {
		v := storage.VolumeFile{Manga: m.ID, File: filepath.Base(f.path), Format: f.format.String(), Created: f.modTime}
		if info, err := s.FS.Stat(f.path); err == nil {
			v.Size = info.Size()
		}
		if f.manifest == nil {
			stem := strings.TrimSuffix(v.File, chapterExt(v.File))
			match := volumeStem.FindStringSubmatch(stem)
			if known[f.path] || f.kept || !hasKept || match == nil || slices.Contains(PackFormats, f.format) {
				out = append(out, f)
				continue
			}
			n, _ := strconv.ParseFloat(match[1], 32)
			v.Volume = float32(n)
			known[f.path] = true
			if err := s.Library.SetVolumeFile(v); err != nil {
				return nil, err
			}
			continue
		}
		v.Volume = f.manifest.Volume
		for _, c := range f.manifest.Chapters {
			if kept[key{c.Number, c.Volume}] || c.Volume == 0 && kept[key{c.Number, 0}] || noVolume[c.Number] && volumes[c.Number] == 1 {
				continue
			}
			v.Packed = true
			packed := chapterFile{path: filepath.Join(f.path, c.Name()), format: libmangal.FormatCBZ, hasNumber: true, number: c.Number, title: c.Title,
				url: c.URL, pages: c.Pages, modTime: f.modTime, volume: c.Volume}
			if c.Provider != "" {
				packed.origin = Origin{Provider: c.Provider, MangaID: c.MangaID, ChapterURL: c.URL}
			}
			out = append(out, packed)
		}
		known[f.path] = true
		if err := s.Library.SetVolumeFile(v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s Scanner) walkChapters(dir string, depth int, files *[]chapterFile, known map[string]bool) error {
	entries, err := afero.ReadDir(s.FS, dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		path := filepath.Join(dir, name)
		if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".part") || slices.Contains(notChapters, name) {
			continue
		}
		if e.IsDir() {
			images, err := s.countImages(path)
			if err != nil {
				return err
			}
			if images > 0 {
				f := chapterFile{path: path, format: libmangal.FormatImages, pages: images, modTime: e.ModTime()}
				f.number, f.hasNumber = numberFromName(name)
				f.volume = fileVolume(path, 0)
				*files = append(*files, f)
			} else if depth == 0 {
				// a volume folder
				if err := s.walkChapters(path, depth+1, files, known); err != nil {
					return err
				}
			}
			continue
		}
		format, ok := libmangal.FormatOf(name)
		if !ok {
			continue
		}
		f := chapterFile{path: path, format: format, modTime: e.ModTime()}
		if !known[path] && (format == libmangal.FormatCBZ || format == libmangal.FormatZIP || format == libmangal.FormatEPUB) {
			s.readZip(&f)
		}
		if !f.hasNumber {
			f.number, f.hasNumber = numberFromName(name)
		}
		f.volume = fileVolume(path, f.volume)
		*files = append(*files, f)
	}
	return nil
}

func (s Scanner) countImages(dir string) (int, error) {
	entries, err := afero.ReadDir(s.FS, dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		// a volume folder's cover isn't a page
		if !e.IsDir() && !slices.Contains(CoverFiles, strings.ToLower(e.Name())) && slices.Contains(imageExts, strings.ToLower(filepath.Ext(e.Name()))) {
			n++
		}
	}
	return n, nil
}

// readZip counts the pages and reads the chapter from its ComicInfo.xml, if any. A file
// it can't read is logged, the chapter's number then comes from its name.
func (s Scanner) readZip(f *chapterFile) {
	warn := func(format string, a ...any) {
		log.Warn("scan %s: %s", f.path, fmt.Sprintf(format, a...))
	}
	file, err := s.FS.Open(f.path)
	if err != nil {
		warn("%s", err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		warn("%s", err)
		return
	}
	readerAt, ok := file.(io.ReaderAt)
	if !ok {
		warn("can't be read as a zip")
		return
	}
	r, err := zip.NewReader(readerAt, stat.Size())
	if err != nil {
		warn("%s", err)
		return
	}
	if m, ok, err := volfile.ReadManifest(r); err != nil {
		warn("%s", err)
	} else if ok {
		f.manifest = &m
		return
	}
	for _, entry := range r.File {
		if slices.Contains(imageExts, strings.ToLower(filepath.Ext(entry.Name))) {
			f.pages++
			continue
		}
		if entry.Name != metadata.FilenameComicInfoXML {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			warn("%s: %s", entry.Name, err)
			continue
		}
		info, err := metadata.ReadComicInfoXML(rc)
		_ = rc.Close()
		if err != nil {
			warn("%s", err)
			continue
		}
		if !info.NoNumber {
			f.number, f.hasNumber = info.Number, true
		}
		f.title, f.series, f.url = info.Title, info.Series, info.Web
		f.volume = float32(info.Volume)
		// new downloads note it after libmangal's line, older fills before it
		f.origin, _ = ParseNotes(info.NotesFooter + "\n" + info.Notes)
	}
}

func numberFromName(name string) (float32, bool) {
	for _, re := range []*regexp.Regexp{bracketNumber, chapterNumber} {
		if m := re.FindStringSubmatch(name); m != nil {
			if n, err := strconv.ParseFloat(m[1], 32); err == nil {
				return float32(n), true
			}
		}
	}
	return 0, false
}
