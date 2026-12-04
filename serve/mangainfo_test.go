package serve

import (
	"slices"
	"testing"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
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
