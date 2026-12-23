package core

import (
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// Resolve is what the provider's manga is: its library manga when the library has it
// (under the provider's current or an old id), else itself (storage.Library.Resolve). A
// key with a library manga is as it is.
func (e Env) Resolve(key storage.TrackKey) (storage.TrackKey, error) {
	if key.Manga != 0 {
		return storage.TrackKey{Manga: key.Manga}, nil
	}
	if key.Provider == "" || key.MangaID == "" {
		return key, invalid("a library manga, or a provider and manga id, is needed")
	}
	return e.Storage.Library().Resolve(e.providerInfo(key.Provider), key.MangaID)
}

// providerInfo is the installed provider's info (with its old ids), its id alone when it
// isn't installed.
func (e Env) providerInfo(id string) libmangal.ProviderInfo {
	if e.Loaders != nil {
		if loaders, err := e.Loaders(); err == nil {
			if l, _, ok := libmangal.FindLoader(loaders, id); ok {
				return l.Info()
			}
		}
	}
	return libmangal.ProviderInfo{ID: id}
}

// OldSite is the name of the provider's old site the chapter was downloaded from (MangaSee
// for Weeb Central), "" for its current one: a page there no longer opens.
func (e Env) OldSite(d storage.Download) string {
	if d.ChapterURL == "" {
		return ""
	}
	return library.OldSite(e.providerInfo(d.Provider), library.SiteHost(d.ChapterURL))
}

// ReadSet is the user's reads of the manga (History.ReadSet): a provider's manga is
// resolved (Resolve), outside the library its reads under the provider's old ids count too
// (until they're migrated).
func (e Env) ReadSet(user string, key storage.TrackKey) (storage.ReadSet, error) {
	if key.Manga != 0 {
		return e.Storage.History().Of(user).ReadSet(key)
	}
	return e.providerReadSet(user, e.providerInfo(key.Provider), key.MangaID)
}

func (e Env) providerReadSet(user string, provider libmangal.ProviderInfo, mangaID string) (storage.ReadSet, error) {
	key, err := e.Storage.Library().Resolve(provider, mangaID)
	if err != nil {
		return nil, err
	}
	var old []string
	for _, a := range provider.History {
		old = append(old, a.ID)
	}
	return e.Storage.History().Of(user).ReadSet(key, old...)
}
