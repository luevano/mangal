package inline

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
)

// byIDProvider gets mangas by id (a Lua provider's MangaByID), its searches fail the test.
type byIDProvider struct {
	fakeProvider
	t *testing.T
}

func (p *byIDProvider) SearchMangas(context.Context, string) ([]mangadata.Manga, error) {
	p.t.Error("searched instead of getting the manga by id")
	return nil, nil
}

func (*byIDProvider) MangaByID(_ context.Context, id string) (mangadata.Manga, bool, error) {
	if id != "frieren" {
		return nil, false, nil
	}
	return &fakeManga{mangadata.MangaInfo{Title: "Frieren", ID: id}}, true, nil
}

type byIDLoader struct {
	fakeLoader
	t *testing.T
}

func (l byIDLoader) Load(context.Context) (libmangal.Provider, error) {
	return &byIDProvider{t: l.t}, nil
}

func TestSearchByID(t *testing.T) {
	useClient(t, byIDLoader{t: t})
	for _, args := range []Args{
		{ID: "frieren", Provider: "fake", MangaSelector: "all"},
		{ID: "frieren", Provider: "fake", MangaSelector: "exact"},
		// deprecated
		{Query: "mid:frieren", Provider: "fake", MangaSelector: "all"},
	} {
		_, results, err := search(context.Background(), args)
		if err != nil || len(results) != 1 || results[0].Manga.Info().ID != "frieren" {
			t.Fatalf("%+v: got %v, %v", args, results, err)
		}
	}
	if _, _, err := search(context.Background(), Args{ID: "other", Provider: "fake", MangaSelector: "all"}); err == nil {
		t.Error("unknown id: no error")
	}

	// without MangaByID it's an error, not a search of the query
	useClient(t, fakeLoader{})
	if _, _, err := search(context.Background(), Args{ID: "frieren", Provider: "fake", MangaSelector: "all"}); !errors.Is(err, libmangal.ErrMangaByIDUnsupported) {
		t.Errorf("got %v, want ErrMangaByIDUnsupported", err)
	}
}

// knownLibrary has chapter 1 downloaded and 1-2 read.
type knownLibrary struct {
	core.Library
	reqs *[]core.ChapterFilesReq
}

func (l knownLibrary) ChapterFiles(_ context.Context, req core.ChapterFilesReq) (core.ChapterFiles, error) {
	*l.reqs = append(*l.reqs, req)
	return core.ChapterFiles{Found: true, Downloads: []storage.Download{{Chapter: 1}}, Read: storage.ReadSet{1: {{Chapter: 1}}, 2: {{Chapter: 2}}}}, nil
}

func TestChaptersNewUnread(t *testing.T) {
	c := useClient(t, fakeLoader{})
	var reqs []core.ChapterFilesReq
	old := localLibrary
	t.Cleanup(func() { localLibrary = old })
	localLibrary = func() (core.Library, error) { return knownLibrary{reqs: &reqs}, nil }

	manga := &fakeManga{mangadata.MangaInfo{Title: "Frieren", ID: "frieren"}}
	for sel, want := range map[string][]float32{"new": {2, 3}, "unread": {3}, "1,unread": {1, 3}} {
		got, err := chapters(context.Background(), c, Args{ChapterSelector: sel}, manga)
		var numbers []float32
		for _, ch := range got {
			numbers = append(numbers, ch.Info().Number)
		}
		if err != nil || !slices.Equal(numbers, want) {
			t.Errorf("%s: %v, %v; want %v", sel, numbers, err, want)
		}
	}
	if len(reqs) != 3 || reqs[0].MangaID != "frieren" || reqs[0].Provider.ID != c.Info().ID {
		t.Errorf("lookups %+v", reqs)
	}
	// the library is only read for new and unread
	if _, err := chapters(context.Background(), c, Args{ChapterSelector: "1-2"}, manga); err != nil || len(reqs) != 3 {
		t.Errorf("1-2: %v, %d lookups", err, len(reqs))
	}
}
