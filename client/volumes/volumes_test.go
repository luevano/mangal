package volumes

import (
	"slices"
	"testing"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
)

type chapter struct {
	mangadata.Chapter
	n, v float32
}
type volume struct {
	mangadata.Volume
	n float32
}

func (c chapter) Info() mangadata.ChapterInfo { return mangadata.ChapterInfo{Number: c.n} }
func (c chapter) Volume() mangadata.Volume    { return volume{n: c.v} }
func (v volume) Info() mangadata.VolumeInfo   { return mangadata.VolumeInfo{Number: v.n} }

func list(volumes map[float32][]float32) []mangadata.Chapter {
	var out []mangadata.Chapter
	for v, ns := range volumes {
		for _, n := range ns {
			out = append(out, chapter{n: n, v: v})
		}
	}
	return out
}

func TestRestart(t *testing.T) {
	for name, tc := range map[string]struct {
		volumes map[float32][]float32
		want    bool
	}{
		"each volume":                 {map[float32][]float32{1: {1, 2, 3}, 2: {1, 2, 3, 4}, 3: {1}}, true},
		"after a prologue":            {map[float32][]float32{1: {0, 1, 2}, 2: {1, 2}}, true},
		"only once":                   {map[float32][]float32{1: {1, 2, 3}, 2: {1, 2}, 6: {109}, 7: {14, 15}, 8: {30}}, true},
		"going on":                    {map[float32][]float32{1: {1, 2, 3}, 2: {4, 5}, 3: {6}}, false},
		"a chapter in two volumes":    {map[float32][]float32{1: {1, 2, 3}, 2: {3}}, false},
		"one volume named by mistake": {map[float32][]float32{1: {1, 2}, 2: {3, 4}, 3: {5, 6}, 50: {1}}, false},
		"no volumes":                  {map[float32][]float32{0: {1, 2, 3}}, false},
	} {
		if got := Restart(list(tc.volumes)); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestNewer(t *testing.T) {
	extras := []mangadata.Chapter{chapter{n: 2, v: 1}, chapter{n: 3, v: 2}, chapter{n: 1, v: 3}}
	newer, older := Newer(extras, []storage.Download{{Volume: 1, Chapter: 5}, {Volume: 2, Chapter: 2}})
	at := func(chs []mangadata.Chapter) (out []selector.Position) {
		for _, c := range chs {
			out = append(out, selector.PositionOf(c))
		}
		return out
	}
	if !slices.Equal(at(newer), []selector.Position{{Volume: 2, Number: 3}, {Volume: 3, Number: 1}}) || len(older) != 1 {
		t.Errorf("newer %v, older %v", at(newer), at(older))
	}
	if newer, _ := Newer(extras, []storage.Download{{Chapter: 5}}); len(newer) != 0 {
		t.Errorf("a library without volumes: newer %v", at(newer))
	}
}
