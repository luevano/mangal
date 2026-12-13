package apiconv

import (
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Version is a chapter version as the API answers it.
func Version(v storage.Version) apiv1.ChapterVersion {
	out := apiv1.ChapterVersion{Id: v.ID, Download: v.Download, Kind: v.Kind, Format: v.Format, Size: v.Size, Created: v.Created,
		File: optString(v.File), Provider: optString(v.Provider), ChapterUrl: optString(v.ChapterURL)}
	if len(v.Steps) != 0 {
		out.Steps = &v.Steps
	}
	if v.Pages != 0 {
		out.Pages = &v.Pages
	}
	if v.Active {
		out.Active = &v.Active
	}
	return out
}

// VersionOf is the API's chapter version.
func VersionOf(v apiv1.ChapterVersion) storage.Version {
	return storage.Version{ID: v.Id, Download: v.Download, File: deref(v.File), Kind: v.Kind, Steps: deref(v.Steps), Provider: deref(v.Provider),
		ChapterURL: deref(v.ChapterUrl), Format: v.Format, Size: v.Size, Pages: deref(v.Pages), Created: v.Created, Active: deref(v.Active)}
}

// VersionList is a library manga's chapter versions as the API answers them.
func VersionList(l core.VersionList) apiv1.VersionList {
	out := apiv1.VersionList{Manga: l.Manga, Versions: make([]apiv1.ChapterVersion, len(l.Versions)), KeepOriginal: optString(l.KeepOriginal), KeepOriginalDefault: l.KeepOriginalDefault}
	for i, v := range l.Versions {
		out.Versions[i] = Version(v)
	}
	return out
}

// VersionListOf is the API's chapter versions of a library manga.
func VersionListOf(l apiv1.VersionList) core.VersionList {
	out := core.VersionList{Manga: l.Manga, Versions: make([]storage.Version, len(l.Versions)), KeepOriginal: deref(l.KeepOriginal), KeepOriginalDefault: l.KeepOriginalDefault}
	for i, v := range l.Versions {
		out.Versions[i] = VersionOf(v)
	}
	return out
}
