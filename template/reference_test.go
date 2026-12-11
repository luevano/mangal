package template

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

// every field the manga name template has is in the reference, and each one runs
func TestMangaReferenceIsComplete(t *testing.T) {
	refs := MangaReference()
	has := func(expr string) bool {
		return slices.ContainsFunc(refs, func(r Ref) bool { return strings.Contains(r.Expr, expr) })
	}
	for m := range reflect.TypeFor[metadata.Metadata]().Methods() {
		if !has(".Metadata." + m.Name) {
			t.Errorf(".Metadata.%s isn't in the reference", m.Name)
		}
	}
	for _, typ := range []struct {
		prefix string
		t      reflect.Type
	}{{".Manga.", reflect.TypeFor[mangadata.MangaInfo]()}, {".Provider.", reflect.TypeFor[libmangal.ProviderInfo]()}} {
		for f := range typ.t.Fields() {
			if f.Type.Kind() == reflect.String && !has(typ.prefix+f.Name) {
				t.Errorf("%s%s isn't in the reference", typ.prefix, f.Name)
			}
		}
	}
	for _, f := range Funcs {
		if !has(f.Name) {
			t.Errorf("func %s isn't in the reference", f.Name)
		}
	}
	for _, r := range refs {
		expr := r.Expr
		if !r.Func {
			expr = "{{ " + expr + " }}"
		}
		if _, err := Exec(expr, sample); err != nil {
			t.Errorf("%s: %v", r.Expr, err)
		}
	}
	if got := refs[0]; got.Expr != ".Name" || got.Example != "One Piece (1997) [alid-30013]" {
		t.Errorf("first ref %+v", got)
	}
}

func TestCheckManga(t *testing.T) {
	for _, c := range []struct {
		text     string
		fallback bool
		want     Problem
	}{
		{text: "{{ .Name | sanitize }}"},
		{text: "{{ .Manga.Title | sanitize }}", fallback: true},
		{text: "{{ with .Metadata }}{{ .Title }}{{ else }}{{ .Manga.Title }}{{ end }}", fallback: true},
		{text: "a\n{{ .Name", want: Problem{Message: "unclosed action", Line: 2}},
		{text: "{{ .Name | nope }}", want: Problem{Message: `function "nope" not defined`, Line: 1}},
		{text: "{{ .Metadata.Nope }}", want: Problem{Message: "can't evaluate field Nope in type metadata.Metadata", Line: 1, Col: 12}},
		{text: "{{ .Metadata.Title }}", fallback: true, want: Problem{Message: "nil pointer evaluating metadata.Metadata.Title", Line: 1, Col: 12}},
		{text: "{{ index .Metadata.Translators 0 }}"},
		{text: "{{ .Manga.Title }}/x", want: Problem{Message: `for One Piece it gives "One Piece/x" isn't a file name (it has a path separator)`}},
	} {
		got := CheckManga(c.text, c.fallback)
		switch {
		case got == nil && c.want.Message != "":
			t.Errorf("%q: no problem, want %+v", c.text, c.want)
		case got != nil && *got != c.want:
			t.Errorf("%q: %+v, want %+v", c.text, *got, c.want)
		}
	}
}

func TestMangaChecked(t *testing.T) {
	provider := libmangal.ProviderInfo{ID: "p", Name: "Prov"}
	in := libmangal.NameInput{Provider: provider, Manga: mangadata.MangaInfo{Title: "Berserk", ID: "1"}}
	name, fallback, err := MangaChecked("{{ .Name }}", "{{ .Manga.Title }} fb", in)
	if name != "Berserk fb" || !fallback || err != nil {
		t.Errorf("no metadata: %q %v %v", name, fallback, err)
	}
	name, _, err = MangaChecked("", "{{ .Manga.Nope }}", in)
	if p, ok := err.(*Problem); !ok || p.Col == 0 || name == "" {
		t.Errorf("execution error: %q %#v", name, err)
	}
}
