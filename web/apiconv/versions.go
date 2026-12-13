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
	if v.Info != nil {
		info := ChapterInfo(*v.Info)
		out.Info = &info
	}
	return out
}

// VersionOf is the API's chapter version.
func VersionOf(v apiv1.ChapterVersion) storage.Version {
	return storage.Version{ID: v.Id, Download: v.Download, File: deref(v.File), Kind: v.Kind, Steps: deref(v.Steps), Provider: deref(v.Provider),
		ChapterURL: deref(v.ChapterUrl), Format: v.Format, Size: v.Size, Pages: deref(v.Pages), Created: v.Created, Active: deref(v.Active), Info: chapterInfoOf(v.Info)}
}

func nonZero[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

// ChapterInfo is what a chapter file is made of as the API answers it.
func ChapterInfo(i storage.ChapterInfo) apiv1.ChapterFileInfo {
	out := apiv1.ChapterFileInfo{Size: i.Size, Mtime: i.MTime, Pages: i.Pages, Read: i.Read,
		MinWidth: nonZero(i.MinWidth), MaxWidth: nonZero(i.MaxWidth), MinHeight: nonZero(i.MinHeight), MaxHeight: nonZero(i.MaxHeight),
		Width: nonZero(i.Width), Height: nonZero(i.Height), Spreads: nonZero(i.Spreads), ImageBytes: nonZero(i.ImageBytes)}
	if len(i.ImageFormats) != 0 {
		out.ImageFormats = &i.ImageFormats
	}
	return out
}

// ChapterInfoOf is the API's chapter file info.
func ChapterInfoOf(i apiv1.ChapterFileInfo) storage.ChapterInfo {
	return storage.ChapterInfo{Size: i.Size, MTime: i.Mtime, Pages: i.Pages, Read: i.Read, ImageFormats: deref(i.ImageFormats),
		MinWidth: deref(i.MinWidth), MaxWidth: deref(i.MaxWidth), MinHeight: deref(i.MinHeight), MaxHeight: deref(i.MaxHeight),
		Width: deref(i.Width), Height: deref(i.Height), Spreads: deref(i.Spreads), ImageBytes: deref(i.ImageBytes)}
}

func chapterInfoOf(i *apiv1.ChapterFileInfo) *storage.ChapterInfo {
	if i == nil {
		return nil
	}
	out := ChapterInfoOf(*i)
	return &out
}

// ChapterDetails is a library chapter as the API answers it.
func ChapterDetails(d core.ChapterDetails) apiv1.ChapterDetails {
	out := apiv1.ChapterDetails{Download: Download(d.Download), Info: ChapterInfo(d.Info)}
	if len(d.Versions) != 0 {
		list := mapList(d.Versions, Version)
		out.Versions = &list
	}
	return out
}

// ChapterDetailsOf is the API's library chapter.
func ChapterDetailsOf(d apiv1.ChapterDetails) core.ChapterDetails {
	return core.ChapterDetails{Download: DownloadOf(d.Download), Info: ChapterInfoOf(d.Info), Versions: mapList(deref(d.Versions), VersionOf)}
}

// VersionList is a library manga's chapter versions as the API answers them.
func VersionList(l core.VersionList) apiv1.VersionList {
	out := apiv1.VersionList{Manga: l.Manga, Versions: make([]apiv1.ChapterVersion, len(l.Versions)), KeepOriginal: optString(l.KeepOriginal), KeepOriginalDefault: l.KeepOriginalDefault}
	if len(l.Upscalers) != 0 {
		list := mapList(l.Upscalers, func(u core.UpscalerInfo) apiv1.UpscalerInfo {
			return apiv1.UpscalerInfo{Tool: u.Tool, Key: u.Key, Ready: u.Ready, Error: optString(u.Error)}
		})
		out.Upscalers = &list
	}
	for i, v := range l.Versions {
		out.Versions[i] = Version(v)
	}
	return out
}

// VersionListOf is the API's chapter versions of a library manga.
func VersionListOf(l apiv1.VersionList) core.VersionList {
	out := core.VersionList{Manga: l.Manga, Versions: make([]storage.Version, len(l.Versions)), KeepOriginal: deref(l.KeepOriginal), KeepOriginalDefault: l.KeepOriginalDefault,
		Upscalers: mapList(deref(l.Upscalers), func(u apiv1.UpscalerInfo) core.UpscalerInfo {
			return core.UpscalerInfo{Tool: u.Tool, Key: u.Key, Ready: u.Ready, Error: deref(u.Error)}
		})}
	for i, v := range l.Versions {
		out.Versions[i] = VersionOf(v)
	}
	return out
}

// Upscale is an upscaler's options as the API takes them.
func Upscale(u *core.Upscale) *apiv1.Upscale {
	if u == nil {
		return nil
	}
	return &apiv1.Upscale{Tool: u.Tool, Scale: nonZero(u.Scale), Noise: nonZero(u.Noise), Model: optString(u.Model)}
}

// UpscaleOf is the API's upscaler options.
func UpscaleOf(u *apiv1.Upscale) *core.Upscale {
	if u == nil {
		return nil
	}
	return &core.Upscale{Tool: u.Tool, Scale: deref(u.Scale), Noise: deref(u.Noise), Model: deref(u.Model)}
}
