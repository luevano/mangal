package client

import (
	"context"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/util/cache"
)

// markDownloaded counts the highest chapter downloaded as a read on AniList
// (the local user's read.history.anilist_on_download, off in incognito) when its library manga is tracked
// there (TrackRead). Reads to the temp dir aren't downloads. A failed sync is only logged,
// the chapters are downloaded.
func markDownloaded(ctx context.Context, provider string, results Results, options libmangal.DownloadOptions) {
	if options.Directory == path.Temp() || ctx.Err() != nil {
		return
	}
	user, err := cache.LocalUser()
	if err != nil {
		log.Error("%s", err)
		return
	}
	if !UserSetting(user, config.UserReadAnilistOnDownload) {
		return
	}
	var last *Result
	for _, r := range results {
		if r.Succeed() && (last == nil || r.Chapter.Info().Number > last.Chapter.Info().Number) {
			last = r
		}
	}
	if last == nil {
		return
	}
	manga := last.Chapter.Volume().Manga()
	st, err := cache.Storage()
	if err != nil {
		log.Error("library: %s", err)
		return
	}
	key, err := st.Library().Resolve(libmangal.ProviderInfo{ID: provider}, manga.Info().ID)
	if ok := key.Manga != 0; err != nil || !ok {
		log.Info("%q isn't in the library, its progress isn't set on download (%v)", manga, err)
		return
	}
	synced, err := trackRead(ctx, st, user, key, last.Chapter.Info().Number, []metadata.IDCode{metadata.IDCodeAnilist})
	if err != nil {
		log.Warn("set the anilist progress of %q on download: %s", manga, err)
	} else if len(synced) > 0 {
		log.Info("anilist progress of %q set to chapter %g on download", manga, last.Chapter.Info().Number)
	}
}
