package apiconv

import (
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Version is a chapter version as the API answers it.
func Version(v storage.Version) apiv1.ChapterVersion {
	out := apiv1.ChapterVersion{Id: v.ID, Download: v.Download, Kind: v.Kind, Format: v.Format, Size: v.Size, Created: v.Created,
		File: optString(v.File), Provider: optString(v.Provider), ChapterUrl: optString(v.ChapterURL),
		MangaId: optString(v.MangaID), MangaTitle: optString(v.MangaTitle), ChapterTitle: optString(v.ChapterTitle), Chapter: v.Chapter, Source: nonZero(v.Source), PageFormat: optString(v.PageFormat)}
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
		ChapterURL: deref(v.ChapterUrl), MangaID: deref(v.MangaId), MangaTitle: deref(v.MangaTitle), ChapterTitle: deref(v.ChapterTitle), Chapter: v.Chapter, Source: deref(v.Source),
		Format: v.Format, Size: v.Size, Pages: deref(v.Pages), Created: v.Created, Active: deref(v.Active), Info: chapterInfoOf(v.Info), PageFormat: deref(v.PageFormat)}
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
		list := mapList(l.Upscalers, UpscalerInfo)
		out.Upscalers = &list
	}
	out.Processing = Processing(l.Processing)
	out.Effective, out.Profile = *Processing(&l.Effective), optString(l.Profile)
	out.ProfileOwnerless, out.ProfileDeleted = optTrue(l.ProfileOwnerless), optTrue(l.ProfileDeleted)
	for i, v := range l.Versions {
		out.Versions[i] = Version(v)
	}
	return out
}

// VersionListOf is the API's chapter versions of a library manga.
func VersionListOf(l apiv1.VersionList) core.VersionList {
	out := core.VersionList{Manga: l.Manga, Versions: make([]storage.Version, len(l.Versions)), KeepOriginal: deref(l.KeepOriginal), KeepOriginalDefault: l.KeepOriginalDefault,
		Upscalers: mapList(deref(l.Upscalers), UpscalerInfoOf), Processing: ProcessingOf(l.Processing), Effective: *ProcessingOf(&l.Effective), Profile: deref(l.Profile),
		ProfileOwnerless: deref(l.ProfileOwnerless), ProfileDeleted: deref(l.ProfileDeleted)}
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

// UpscalerInfo is whether an upscaler is set up, as the API answers it.
func UpscalerInfo(u core.UpscalerInfo) apiv1.UpscalerInfo {
	return apiv1.UpscalerInfo{Tool: u.Tool, Key: u.Key, Ready: u.Ready, Error: optString(u.Error), Path: optString(u.Path), FromPath: optTrue(u.FromPath)}
}

// UpscalerInfoOf is the API's upscaler info.
func UpscalerInfoOf(u apiv1.UpscalerInfo) core.UpscalerInfo {
	return core.UpscalerInfo{Tool: u.Tool, Key: u.Key, Ready: u.Ready, Error: deref(u.Error), Path: deref(u.Path), FromPath: deref(u.FromPath)}
}

// Processing is a processing of new chapters as the API takes it, nil for nil.
func Processing(p *core.Processing) *apiv1.Processing {
	if p == nil {
		return nil
	}
	return &apiv1.Processing{Profile: nonZero(p.Profile), Split: nonZero(p.Split), SplitMode: optString(p.SplitMode), Format: optString(p.Format), Direction: optString(p.Direction), Upscale: Upscale(p.Upscale), Webp: nonZero(p.WebP), Quality: nonZero(p.Quality)}
}

// ProcessingOf is the API's processing of new chapters.
func ProcessingOf(p *apiv1.Processing) *core.Processing {
	if p == nil {
		return nil
	}
	return &core.Processing{Profile: deref(p.Profile), Split: deref(p.Split), SplitMode: deref(p.SplitMode), Format: deref(p.Format), Direction: deref(p.Direction), Upscale: UpscaleOf(p.Upscale), WebP: deref(p.Webp), Quality: deref(p.Quality)}
}

// ProcessingInfo is the server's default processing and upscalers as the API answers them.
func ProcessingInfo(i core.ProcessingInfo) apiv1.ProcessingInfo {
	return apiv1.ProcessingInfo{Default: *Processing(&i.Default), DefaultProfile: optString(i.DefaultProfile), Upscalers: mapList(i.Upscalers, UpscalerInfo)}
}

// DownloadProcessing is what a download gets, its processing absent when it does nothing.
func DownloadProcessing(d core.DownloadProcessing) apiv1.DownloadProcessing {
	out := apiv1.DownloadProcessing{Format: d.Format, Profile: optString(d.Profile), ProfileDeleted: optTrue(d.ProfileDeleted), Library: nonZero(d.Library)}
	if d.Processing.Any() {
		out.Processing = Processing(&d.Processing)
	}
	return out
}

// ProcessingInfoOf is the API's processing info.
func ProcessingInfoOf(i apiv1.ProcessingInfo) core.ProcessingInfo {
	return core.ProcessingInfo{Default: *ProcessingOf(&i.Default), DefaultProfile: deref(i.DefaultProfile), Upscalers: mapList(i.Upscalers, UpscalerInfoOf)}
}

// ProcessingProfile is a processing profile as the API answers it.
func ProcessingProfile(p core.ProcessingProfile) apiv1.ProcessingProfile {
	out := apiv1.ProcessingProfile{Id: p.ID, Name: p.Name, Global: p.Global, Owner: optString(p.Owner), Processing: *Processing(&p.Processing),
		Created: p.Created, Updated: p.Updated, Default: optTrue(p.Default), Ownerless: optTrue(p.Ownerless), Mine: optTrue(p.Mine)}
	if len(p.UsedBy) != 0 {
		out.UsedBy = new(mapList(p.UsedBy, func(u core.ProfileUse) apiv1.ProfileUse { return apiv1.ProfileUse{Manga: u.Manga, Title: u.Title} }))
	}
	return out
}

// ProcessingProfileOf is the API's processing profile.
func ProcessingProfileOf(p apiv1.ProcessingProfile) core.ProcessingProfile {
	return core.ProcessingProfile{ID: p.Id, Name: p.Name, Global: p.Global, Owner: deref(p.Owner), Processing: *ProcessingOf(&p.Processing),
		Created: p.Created, Updated: p.Updated, Default: deref(p.Default), Ownerless: deref(p.Ownerless), Mine: deref(p.Mine),
		UsedBy: mapList(deref(p.UsedBy), func(u apiv1.ProfileUse) core.ProfileUse { return core.ProfileUse{Manga: u.Manga, Title: u.Title} })}
}
