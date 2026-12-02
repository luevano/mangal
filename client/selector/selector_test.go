package selector

import (
	"errors"
	"slices"
	"testing"

	"github.com/luevano/libmangal/mangadata"
)

type manga struct {
	mangadata.Manga
	title string
}

func (m manga) Info() mangadata.MangaInfo { return mangadata.MangaInfo{Title: m.title} }

type chapter struct {
	mangadata.Chapter
	number float32
}

func (c chapter) Info() mangadata.ChapterInfo { return mangadata.ChapterInfo{Number: c.number} }

func TestMangas(t *testing.T) {
	mangas := []mangadata.Manga{manga{title: "Solo Leveling"}, manga{title: "Solo Leveling: Ragnarok"}, manga{title: "Other"}}
	tests := []struct {
		sel, query string
		mangas     []mangadata.Manga
		want       []int
	}{
		{"all", "solo", mangas, []int{0, 1, 2}},
		{"first", "solo", mangas, []int{0}},
		{"last", "solo", mangas, []int{2}},
		{" 1 ", "solo", mangas, []int{1}},
		{"exact", "solo leveling", mangas, []int{0}},
		{"exact", "solo", mangas, nil},
		{"closest", "ragnarok", mangas, []int{1}},
		{"closest", "zzz", mangas, nil},
		{"3", "solo", mangas, nil},
		{"-1", "solo", mangas, nil},
		{"bad", "solo", mangas, nil},
		{"first", "solo", nil, nil},
		// an id query picks the only result
		{"all", "mid: 123", mangas[:1], []int{0}},
		{"id", "manga-id: 123", mangas[:1], []int{0}},
		{"id", "mid: 123", mangas, nil},
		{"first", "mid: 123", mangas[:1], nil},
		// "id" inside a title isn't an id query
		{"all", "humid: x", mangas, []int{0, 1, 2}},
	}
	for _, tt := range tests {
		got, err := Mangas(tt.sel, tt.query, tt.mangas)
		if tt.want == nil {
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Errorf("Mangas(%q, %q) = %v, %v; want a selector error", tt.sel, tt.query, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("Mangas(%q, %q) = %v, %v; want %v", tt.sel, tt.query, got, err, tt.want)
		}
	}
}

func TestMangasIDError(t *testing.T) {
	mangas := []mangadata.Manga{manga{}, manga{}, manga{}}
	_, err := Mangas("id", "mid: 1", mangas)
	if err == nil || err.Error() != `invalid manga selector "id" (3 mangas found by id, expected 1)` {
		t.Errorf("error = %v", err)
	}
}

func TestChapters(t *testing.T) {
	var chapters []mangadata.Chapter
	for _, n := range []float32{1, 2, 2.5, 3, 3, 10} {
		chapters = append(chapters, chapter{number: n})
	}
	tests := []struct {
		sel  string
		want []float32
	}{
		{"all", []float32{1, 2, 2.5, 3, 3, 10}},
		{"first", []float32{1}},
		{"last", []float32{10}},
		{"2.5", []float32{2.5}},
		{"3", []float32{3, 3}},
		{"2-3", []float32{2, 2.5, 3, 3}},
		{"-2", []float32{1, 2}},
		{"3-", []float32{3, 3, 10}},
		{" 2 - 3 ", []float32{2, 2.5, 3, 3}},
		{"11", nil},
		{"0", nil},
		{"-", nil},
		{"3-2", nil},
		{"2-11", nil},
		{"11-", nil},
		{"a-b", nil},
		{"x", nil},
	}
	for _, tt := range tests {
		got, err := Chapters(tt.sel, chapters)
		if tt.want == nil {
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Errorf("Chapters(%q) = %v, %v; want a selector error", tt.sel, got, err)
			}
			continue
		}
		var numbers []float32
		for _, c := range got {
			numbers = append(numbers, c.Info().Number)
		}
		if err != nil || !slices.Equal(numbers, tt.want) {
			t.Errorf("Chapters(%q) = %v, %v; want %v", tt.sel, numbers, err, tt.want)
		}
	}
}

func TestChaptersEmpty(t *testing.T) {
	if _, err := Chapters("first", nil); !errors.Is(err, ErrNoChapters) {
		t.Errorf("error = %v, want ErrNoChapters", err)
	}
	// in range, but no chapter has the numbers
	chapters := []mangadata.Chapter{chapter{number: 1}, chapter{number: 3}}
	for _, sel := range []string{"2", "1.5-2.5"} {
		if got, err := Chapters(sel, chapters); !errors.Is(err, ErrNoChapters) {
			t.Errorf("Chapters(%q) = %v, %v; want ErrNoChapters", sel, got, err)
		}
	}
}

type titled struct {
	mangadata.Chapter
	number float32
	title  string
	volume float32
}

func (c titled) Info() mangadata.ChapterInfo {
	return mangadata.ChapterInfo{Number: c.number, Title: c.title}
}

func (c titled) Volume() mangadata.Volume { return volume(c.volume) }

type volume float32

func (v volume) Info() mangadata.VolumeInfo { return mangadata.VolumeInfo{Number: float32(v)} }
func (v volume) String() string             { return "" }
func (v volume) Manga() mangadata.Manga     { return nil }

// chapters with the same numbers in volumes 1 and 2 (5 without one), as their positions
func TestChapterVolumes(t *testing.T) {
	var chapters []mangadata.Chapter
	for _, p := range []Position{{1, 1}, {1, 2}, {2, 1}, {2, 2}, {0, 3}} {
		chapters = append(chapters, titled{number: p.Number, volume: p.Volume})
	}
	read := func(v, n float32) bool { return v == 1 || n == 3 }
	tests := []struct {
		sel  string
		want []Position
	}{
		{"1", []Position{{1, 1}, {2, 1}}},
		{"v2:1", []Position{{2, 1}}},
		{"v2:1,v1:2", []Position{{1, 2}, {2, 1}}},
		{"-v2:1", []Position{{1, 1}, {1, 2}, {2, 1}, {0, 3}}[:3]},
		{"v1:2-v2:2", []Position{{1, 2}, {2, 1}, {2, 2}}},
		{"1-2", []Position{{1, 1}, {1, 2}, {2, 1}, {2, 2}}},
		{"unread", []Position{{2, 1}, {2, 2}}},
		{"v3:1", nil},
	}
	for _, tt := range tests {
		got, err := ChaptersWith(tt.sel, chapters, func() (Known, error) { return Known{Read: read}, nil })
		var positions []Position
		for _, c := range got {
			positions = append(positions, PositionOf(c))
		}
		if !slices.Equal(positions, tt.want) || (err == nil) != (tt.want != nil) {
			t.Errorf("ChaptersWith(%q) = %v, %v; want %v", tt.sel, positions, err, tt.want)
		}
	}
	if p, v, err := ParsePosition("v2:1.5"); !v || err != nil || p != (Position{2, 1.5}) || p.String() != "v2:1.5" || (Position{0, 3}).String() != "3" {
		t.Errorf("ParsePosition = %v %t %v", p, v, err)
	}
}

func TestChaptersWith(t *testing.T) {
	var chapters []mangadata.Chapter
	for i, title := range []string{"Prologue", "The Start", "Side Story: Beach", "Arc, Part 1", "Side story: Snow", "Finale"} {
		chapters = append(chapters, titled{number: float32(i + 1), title: title})
	}
	lookups := 0
	lookup := func() (Known, error) {
		lookups++
		return Known{Downloaded: []float32{1, 3}, Read: func(_, n float32) bool { return n == 1 || n == 2 || n == 4 }}, nil
	}
	tests := []struct {
		sel  string
		want []float32
	}{
		{"@side story@", []float32{3, 5}},
		{"@ Part 1@", []float32{4}},
		{"@arc, part@", []float32{4}},
		{"1,3,5-6", []float32{1, 3, 5, 6}},
		{"5-6, 1, 1", []float32{1, 5, 6}},
		{"new", []float32{4, 5, 6}},
		{"unread", []float32{3, 5, 6}},
		{"new,unread", []float32{3, 4, 5, 6}},
		{"@finale@,first", []float32{1, 6}},
		// a list's part without chapters doesn't fail the others
		{"2.5,2", []float32{2}},
		{"@zzz@", nil},
		{"@@", nil},
		{"1,x", nil},
		{"1,7", nil},
	}
	for _, tt := range tests {
		got, err := ChaptersWith(tt.sel, chapters, lookup)
		if tt.want == nil {
			if err == nil {
				t.Errorf("ChaptersWith(%q) = %v; want an error", tt.sel, got)
			}
			continue
		}
		var numbers []float32
		for _, c := range got {
			numbers = append(numbers, c.Info().Number)
		}
		if err != nil || !slices.Equal(numbers, tt.want) {
			t.Errorf("ChaptersWith(%q) = %v, %v; want %v", tt.sel, numbers, err, tt.want)
		}
	}
	if _, err := ChaptersWith("new,unread", chapters, lookup); err != nil || lookups != 4 {
		t.Errorf("lookups = %d, %v; want one per call", lookups, err)
	}
	// nothing downloaded: every chapter is new
	got, _ := ChaptersWith("new", chapters, func() (Known, error) { return Known{}, nil })
	if len(got) != len(chapters) {
		t.Errorf("new without downloads = %d chapters", len(got))
	}
	if _, err := Chapters("unread", chapters); err == nil {
		t.Error("unread without a lookup: no error")
	}
	if _, err := ChaptersWith("new", chapters, func() (Known, error) { return Known{}, errors.New("db") }); err == nil {
		t.Error("a lookup's error is lost")
	}
}
