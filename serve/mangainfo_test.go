package serve

import (
	"context"
	"slices"
	"testing"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// TestProviderMangaInfo: what the provider's metadata tells, for the provider manga page
func TestProviderMangaInfo(t *testing.T) {
	m := &fakeManga{info: mangadata.MangaInfo{ID: "1", Title: "Claymore"}, meta: &mangadata.Metadata{
		Summary:           " A village <i>is</i> gripped. ",
		GenreList:         []string{"Action", " Action", ""},
		TagList:           []string{"Demons"},
		PublicationStatus: metadata.StatusFinished,
		DateStart:         metadata.Date{Year: 2001, Month: 5},
		DateEnd:           metadata.Date{Year: 2014, Month: 10},
	}}
	info := providerMangaInfo(m)
	if info == nil || info.Description != "A village <i>is</i> gripped." || !slices.Equal(info.Genres, []string{"Action"}) || !slices.Equal(info.Tags, []string{"Demons"}) {
		t.Fatalf("info %+v", info)
	}
	if info.Status == nil || *info.Status != apiv1.PublicationStatus("finished") || info.Year == nil || *info.Year != 2001 || info.PublicationRun == nil || *info.PublicationRun != "May 2001 - October 2014" {
		t.Errorf("status %v, year %v, run %v", info.Status, info.Year, info.PublicationRun)
	}
	finished := &fakeManga{meta: &mangadata.Metadata{PublicationStatus: metadata.StatusFinished, DateStart: metadata.Date{Year: 2001, Month: 1}}}
	releasing := &fakeManga{meta: &mangadata.Metadata{PublicationStatus: metadata.StatusReleasing, DateStart: metadata.Date{Year: 2001, Month: 1}}}
	if a, b := *providerMangaInfo(finished).PublicationRun, *providerMangaInfo(releasing).PublicationRun; a != "January 2001" || b != "January 2001 - Present" {
		t.Errorf("no end date: finished %q, releasing %q", a, b)
	}
	if info := providerMangaInfo(&fakeManga{meta: &mangadata.Metadata{}}); info.Year != nil || info.PublicationRun != nil || info.Status != nil || info.Genres == nil {
		t.Errorf("empty metadata: %+v", info)
	}
	if providerMangaInfo(&fakeManga{}) != nil {
		t.Error("no metadata: want nil")
	}
}

// TestBoundPublication: AniList's status and dates replace the provider's, and a manga not
// bound on AniList makes no lookup (a nil client would panic)
func TestBoundPublication(t *testing.T) {
	info := providerMangaInfo(&fakeManga{meta: &mangadata.Metadata{PublicationStatus: metadata.StatusReleasing, DateStart: metadata.Date{Year: 2001, Month: 1}}})
	bindings := []storage.Binding{{Source: metadata.IDCodeKitsu, ID: "1"}}
	if got := boundPublication(context.Background(), nil, info, bindings); got != info || got.DatesFrom != nil || *got.PublicationRun != "January 2001 - Present" {
		t.Errorf("no anilist binding: %+v", got)
	}
	setPublication(info, &mangadata.Metadata{PublicationStatus: metadata.StatusFinished, DateStart: metadata.Date{Year: 2001, Month: 5}, DateEnd: metadata.Date{Year: 2014, Month: 10}})
	if *info.Status != "finished" || *info.Year != 2001 || *info.PublicationRun != "May 2001 - October 2014" {
		t.Errorf("anilist's: status %v, year %v, run %v", *info.Status, *info.Year, *info.PublicationRun)
	}
	setPublication(info, &mangadata.Metadata{})
	if info.Status != nil || info.Year != nil || info.PublicationRun != nil {
		t.Errorf("empty: %+v", info)
	}
}
