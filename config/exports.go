package config

import (
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
)

// DownloadOptions constructs the libmangal.DownloadOptions populated by the Config.
func DownloadOptions() libmangal.DownloadOptions {
	// start from the defaults in case of new additions and build on top of it.
	o := libmangal.DefaultDownloadOptions()
	o.Format = Download.Format.Get()
	o.Directory = Download.Path.Get()
	o.CreateProviderDir = Download.Provider.CreateDir.Get()
	o.CreateMangaDir = Download.Manga.CreateDir.Get()
	o.ReuseMangaDir = Download.Manga.ReuseDir.Get()
	o.CreateVolumeDir = Download.Volume.CreateDir.Get()
	o.SkipIfExists = Download.SkipIfExists.Get()
	o.ImageFormat = Download.ImageFormat.Get()
	o.ImageQuality = Download.ImageQuality.Get()
	o.Strict = Download.Metadata.Strict.Get()
	o.SearchMetadata = Download.Metadata.Search.Get()
	o.DownloadMangaCover = Download.Manga.Cover.Get()
	o.DownloadMangaBanner = Download.Manga.Banner.Get()
	o.WriteSeriesJSON = Download.Metadata.SeriesJSON.Get()
	o.SkipSeriesJSONIfOngoing = Download.Metadata.SkipSeriesJSONIfOngoing.Get()
	o.WriteComicInfoXML = Download.Metadata.ComicInfoXML.Get()
	o.ComicInfoXMLOptions = metadata.DefaultComicInfoOptions()
	o.ComicInfoXMLOptions.LanguageISO = Providers.Filter.Language.Get()
	o.ComicInfoXMLOptions.AddVolume = Download.Metadata.ComicInfoXMLVolume.Get()
	o.ImageTransformer = func(bytes []byte) ([]byte, error) {
		return bytes, nil
	}
	return o
}

func ReadOptions() libmangal.ReadOptions {
	o := libmangal.DefaultReadOptions()
	o.SaveAnilist = Read.History.Anilist.Get()
	// without the provider libmangal would fail the sync
	o.SaveKitsu = Read.History.Kitsu.Get() && Metadata.Kitsu.Enabled.Get()
	// MyAnimeList needs its saved API client too, see client.TrackerEnabled
	o.SaveMyAnimeList = Read.History.MyAnimeList.Get() && Metadata.MyAnimeList.Enabled.Get()
	return o
}

// Incognito is a run that records no read history and syncs no progress (--incognito).
var Incognito bool

// SetIncognito makes this run incognito: the read.history keys off for the run, not saved.
func SetIncognito() error {
	Incognito = true
	h := Read.History
	for _, e := range []*entry[bool, bool]{h.Local, h.Anilist, h.Kitsu, h.MyAnimeList, h.AnilistOnDownload} {
		if err := e.Set(false); err != nil {
			return err
		}
	}
	return nil
}
