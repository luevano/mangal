package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// Fill gets chapters of a provider's manga (Manga) that it can't download from another
// provider (From): they go into Manga's folder as its own chapters (Chapter), recorded as
// From's (storage.Library.RecordFill), the folder staying Manga's.
type Fill struct {
	Provider libmangal.ProviderInfo
	Manga    mangadata.Manga
	From     libmangal.ProviderInfo
	// Folder is where Provider's download of Manga goes (without a volume directory),
	// MangaDir whether it's a manga folder (download.manga.create_dir).
	Folder   string
	MangaDir bool
	// Staging, when set, is where the chapters go instead, nothing recorded: versions of
	// chapters the library has (MANGA-102), adopted after the download.
	Staging string
}

// NewFill is the fill of the client's manga from the provider from, its folder the one
// the client's download of the chapter (one of the manga's) goes to.
func NewFill(ctx context.Context, c *libmangal.Client, manga mangadata.Manga, chapter mangadata.Chapter, from libmangal.ProviderInfo, options libmangal.DownloadOptions) (Fill, error) {
	dir, err := c.ChapterDirContext(ctx, chapter, options)
	if err != nil {
		return Fill{}, fmt.Errorf("folder of %q: %w", manga, err)
	}
	if options.CreateVolumeDir {
		dir = filepath.Dir(dir)
	}
	return Fill{Provider: c.Info(), Manga: manga, From: from, Folder: dir, MangaDir: options.CreateMangaDir}, nil
}

// Chapter is src, From's chapter, as Manga's: the title (its file name and ComicInfo.xml
// Title) and volume, Manga's series metadata; its URL (ComicInfo.xml Web) and pages are
// src's. Its download notes where it's from (library.Origin) in the ComicInfo.xml Notes.
func (f Fill) Chapter(src mangadata.Chapter, title string, volume mangadata.VolumeInfo) mangadata.Chapter {
	info := src.Info()
	srcManga := src.Volume().Manga().Info()
	origin := library.Origin{Provider: f.From.ID, MangaID: srcManga.ID, MangaURL: srcManga.URL, ChapterURL: info.URL}
	// src's own title is nobody else's
	if title != info.Title {
		origin.TitleProvider, origin.TitleMangaID = f.Provider.ID, f.Manga.Info().ID
	}
	info.Title = title
	return fillChapter{src: src, info: info, volume: fillVolume{info: volume, manga: fillManga{Manga: f.Manga, origin: origin}}}
}

type fillChapter struct {
	src    mangadata.Chapter
	info   mangadata.ChapterInfo
	volume fillVolume
	// byVolume: see ByVolume
	byVolume bool
}

func (c fillChapter) String() string              { return c.info.Title }
func (c fillChapter) Info() mangadata.ChapterInfo { return c.info }
func (c fillChapter) Volume() mangadata.Volume    { return c.volume }
func (c fillChapter) Unwrap() mangadata.Chapter   { return c.src }

type fillVolume struct {
	info  mangadata.VolumeInfo
	manga fillManga
}

func (v fillVolume) String() string             { return stringutil.FormatFloat32(v.info.Number) }
func (v fillVolume) Info() mangadata.VolumeInfo { return v.info }
func (v fillVolume) Manga() mangadata.Manga     { return v.manga }

// fillManga is the manga with where its chapters come from.
type fillManga struct {
	mangadata.Manga
	origin library.Origin
}

// DownloadFill downloads the chapters (Fill.Chapter's) with the client, From's, as
// Download does (the provider's lock, rate-limit retries, events), into the fill's
// folder: with Manga's binding as their metadata, a new manga folder getting Manga's
// .libmangal.json.
func DownloadFill(ctx context.Context, client *libmangal.Client, fill Fill, chapters []mangadata.Chapter, options libmangal.DownloadOptions, onEvent func(Event)) Results {
	return downloadWith(ctx, client, chapters, options, onEvent, fill.download)
}

func (f Fill) download(ctx context.Context, client *libmangal.Client, chapter mangadata.Chapter, options libmangal.DownloadOptions) (*metadata.DownloadedChapter, error) {
	manga := chapter.Volume().Manga()
	if !bindingsOff(ctx) {
		bindings, err := bindingsStore()
		if err != nil {
			return nil, err
		}
		loginBound(ctx, bindings, f.Provider.ID, manga.Info().ID)
		bound, err := applyBinding(ctx, bindings, f.Provider.ID, client, manga)
		if err != nil {
			return nil, err
		}
		if bound {
			options.SearchMetadata = false
		}
	}
	options.Directory, options.CreateProviderDir, options.CreateMangaDir = f.Folder, false, false
	if f.Staging != "" {
		options.Directory, options.CreateVolumeDir = f.Staging, false
		// two volumes may have a chapter with the same number, so the same file name
		if v := chapter.Volume().Info().Number; v != 0 {
			options.Directory = filepath.Join(f.Staging, "v"+stringutil.FormatFloat32(v))
		}
	}
	if c, ok := chapter.(fillChapter); ok {
		options.ComicInfoXMLOptions.NotesFooter = notesFooter(c.volume.manga.origin)
	}
	if f.Staging == "" {
		if err := keptApart(ctx, client, chapter, &options); err != nil {
			return nil, err
		}
	}
	down, err := client.DownloadChapterContext(ctx, chapter, options)
	if err != nil && options.Strict && metadata.Validate(manga.Metadata()) != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoMetadata, err)
	}
	if err != nil || f.Staging != "" {
		return down, err
	}

	parent, dir := f.Folder, ""
	if f.MangaDir {
		parent, dir = filepath.Dir(f.Folder), filepath.Base(f.Folder)
		if err := f.ensureDirInfo(ctx, client.FS(), parent, dir, manga); err != nil {
			return nil, err
		}
	}
	home := f.Manga.Info()
	from := mangadata.Chapter(chapter)
	if w, ok := chapter.(mangadata.WrappedChapter); ok {
		from = w.Unwrap()
	}
	// the chapter is downloaded either way, a failed record is only logged
	if err := recordIn(parent, dir, storage.Source{Provider: f.Provider.ID, MangaID: home.ID, Title: home.Title, URL: home.URL}, client.Info().ID, from.Volume().Manga().Info(), chapter, options.Format, down); err != nil {
		log.Error("%s", err)
	}
	return down, nil
}

// ensureDirInfo writes the .libmangal.json of Manga a download of it would write, unless
// the folder has one.
func (f Fill) ensureDirInfo(ctx context.Context, fsys afero.Fs, parent, dir string, manga mangadata.Manga) error {
	folder := filepath.Join(parent, dir)
	if _, err := fsys.Stat(filepath.Join(folder, libmangal.FilenameMangaDirInfo)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	library, err := libraryStore()
	if err != nil {
		return err
	}
	index := libraryIndex{library: library, temp: path.Temp()}
	info, err := index.MangaDirInfoContext(ctx, parent, dir, libmangal.NewMangaDirInfo(f.Provider, manga))
	if err != nil {
		return fmt.Errorf("%s of %q: %w", libmangal.FilenameMangaDirInfo, f.Manga, err)
	}
	if err := libmangal.WriteMangaDirInfo(fsys, folder, info, LibraryModes().File); err != nil {
		return fmt.Errorf("write %s of %q: %w", libmangal.FilenameMangaDirInfo, f.Manga, err)
	}
	return library.RememberMangaDir(parent, dir, info)
}
