package template

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
)

// Ref is a field or function a manga name template can use, for the template editors:
// Expr goes between {{ and }}, Example is what it gives for a sample manga (One Piece on
// MangaDex, AniList metadata).
type Ref struct {
	Expr        string `json:"expr"`
	Description string `json:"description"`
	Example     string `json:"example"`
	// Metadata is a field of the metadata: the fallback template has none (.Metadata is
	// empty, .Name too), wrap it in {{ with .Metadata }}.
	Metadata bool `json:"metadata,omitempty"`
	// Func is a function (or a text/template builtin), not a field.
	Func bool `json:"func,omitempty"`
}

// mangaFields are the manga name template's data (mangaTemplateData): every string field
// and every metadata.Metadata method (tests check), the lists through index.
var mangaFields = []Ref{
	{Expr: ".Name", Description: `"Title (Year) [alid-N]" of the metadata, the default name; empty without metadata`, Metadata: true},
	{Expr: ".Metadata.Title", Description: "the title (English, else romaji, else native)", Metadata: true},
	{Expr: ".Metadata.StartDate.Year", Description: "the year it started", Metadata: true},
	{Expr: ".Metadata.StartDate.Month", Description: "the month it started (0 unknown)", Metadata: true},
	{Expr: ".Metadata.StartDate", Description: "the date it started (YYYY-MM-DD, the known parts)", Metadata: true},
	{Expr: ".Metadata.EndDate.Year", Description: "the year it ended (0 if it hasn't)", Metadata: true},
	{Expr: ".Metadata.ID.Raw", Description: "the metadata site's id", Metadata: true},
	{Expr: ".Metadata.ID.Code", Description: "the metadata site's code (al, kt, mal, mu)", Metadata: true},
	{Expr: ".Metadata.ID.Tag", Description: "the id as a folder tag", Metadata: true},
	{Expr: "index .Metadata.ExtraIDs 0", Description: "the other sites' ids the metadata knows (a list: index picks one)", Metadata: true},
	{Expr: ".Metadata.URL", Description: "the metadata's page", Metadata: true},
	{Expr: ".Metadata.String", Description: "the metadata's display name (the same as .Name)", Metadata: true},
	{Expr: "index .Metadata.AlternateTitles 0", Description: "other titles, most relevant first (a list: index picks one)", Metadata: true},
	{Expr: "index .Metadata.Authors 0", Description: "the authors, most relevant first (a list)", Metadata: true},
	{Expr: "index .Metadata.Artists 0", Description: "the artists (a list)", Metadata: true},
	{Expr: ".Metadata.Translators", Description: "the translators (a list)", Metadata: true},
	{Expr: ".Metadata.Letterers", Description: "the letterers (a list)", Metadata: true},
	{Expr: ".Metadata.Characters", Description: "the characters (a list)", Metadata: true},
	{Expr: "index .Metadata.Genres 0", Description: "the genres (a list)", Metadata: true},
	{Expr: "index .Metadata.Tags 0", Description: "the tags (a list)", Metadata: true},
	{Expr: ".Metadata.Status", Description: "FINISHED, RELEASING, NOT_YET_RELEASED, CANCELLED or HIATUS", Metadata: true},
	{Expr: ".Metadata.Format", Description: "the publication's format", Metadata: true},
	{Expr: ".Metadata.Country", Description: "the country of origin (ISO 3166-1 alpha-2)", Metadata: true},
	{Expr: ".Metadata.Publisher", Description: "the publisher", Metadata: true},
	{Expr: ".Metadata.Chapters", Description: "the chapter count so far (0 unknown)", Metadata: true},
	{Expr: ".Metadata.Score", Description: "the community score, 0 to 5", Metadata: true},
	{Expr: ".Metadata.Description", Description: "the summary", Metadata: true},
	{Expr: ".Metadata.Notes", Description: "extra notes", Metadata: true},
	{Expr: ".Metadata.Cover", Description: "the cover image's url", Metadata: true},
	{Expr: ".Metadata.Banner", Description: "the banner image's url", Metadata: true},
	{Expr: ".Manga.Title", Description: "the provider's title of the manga"},
	{Expr: ".Manga.ID", Description: "the provider's id of the manga"},
	{Expr: ".Manga.URL", Description: "the manga's page on the provider"},
	{Expr: ".Manga.Cover", Description: "the provider's cover url"},
	{Expr: ".Manga.Banner", Description: "the provider's banner url (few have one)"},
	{Expr: ".Provider.Name", Description: "the provider's name"},
	{Expr: ".Provider.ID", Description: "the provider's id"},
	{Expr: ".Provider.Version", Description: "the provider's version"},
	{Expr: ".Provider.Website", Description: "the provider's website"},
	{Expr: ".Provider.Description", Description: "the provider's description"},
	{Expr: ".Provider.Icon", Description: "the provider's icon url"},
}

// builtins are text/template's own functions worth knowing in a name.
var builtins = []Func{
	{Name: "if", Description: "{{ if X }}a{{ else }}b{{ end }}: a when X isn't empty (0, \"\", nil), else b", Example: `{{ if .Metadata.EndDate.Year }}done{{ else }}ongoing{{ end }}`},
	{Name: "with", Description: "{{ with X }}...{{ end }}: X as . inside, nothing when X is empty", Example: `{{ with .Metadata }}{{ .Title }}{{ end }}`},
	{Name: "printf", Description: "formats its arguments (Go's fmt.Sprintf)", Example: `{{ printf "%s [%s]" .Manga.Title .Provider.Name }}`},
	{Name: "index", Description: "an item of a list (from 0)", Example: `{{ index .Metadata.Authors 0 }}`},
	{Name: "slice", Description: "part of a string or list: slice x 0 10 is the first 10", Example: `{{ slice .Manga.Title 0 3 }}`},
	{Name: "len", Description: "the length of a string or list", Example: `{{ len .Metadata.Authors }}`},
	{Name: "eq", Description: "equal (also ne, lt, le, gt, ge), for if", Example: `{{ if eq .Metadata.Status "FINISHED" }}✓ {{ end }}{{ .Manga.Title }}`},
	{Name: "and", Description: "the first empty argument or the last (also or, not), for if", Example: `{{ if and .Metadata .Metadata.StartDate.Year }}{{ .Metadata.StartDate.Year }}{{ end }}`},
}

// sampleMeta is AniList's One Piece.
type sampleMeta struct{ *mangadata.Metadata }

func (sampleMeta) ID() metadata.ID {
	return metadata.ID{Raw: "30013", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}
}

func (m sampleMeta) String() string { return metadata.NameOf(m) }

var sample = func() mangaTemplateData {
	meta := sampleMeta{&mangadata.Metadata{
		EnglishTitle: "One Piece", RomajiTitle: "ONE PIECE", NativeTitle: "ONE PIECE", Synonyms: []string{"Wan Pīsu"},
		CommunityScore: 4.4, Summary: "Gol D. Roger was known as the Pirate King...",
		CoverImage:  "https://s4.anilist.co/file/anilistcdn/media/manga/cover/large/bx30013.jpg",
		BannerImage: "https://s4.anilist.co/file/anilistcdn/media/manga/banner/30013.jpg",
		TagList:     []string{"Pirates"}, GenreList: []string{"Action", "Adventure"}, CharacterList: []string{"Luffy Monkey D."},
		AuthorList: []string{"Eiichiro Oda"}, ArtistList: []string{"Eiichiro Oda"},
		DateStart: metadata.Date{Year: 1997, Month: 7, Day: 22}, ProviderPublisher: "Shueisha",
		PublicationStatus: metadata.StatusReleasing, PublicationFormat: "MANGA", CountryOfOrigin: "JP",
		SourceURL: "https://anilist.co/manga/30013", OtherIDs: []metadata.ID{{Raw: "13", Source: metadata.IDSourceMyAnimeList, Code: metadata.IDCodeMyAnimeList}},
	}}
	return mangaTemplateData{
		Provider: libmangal.ProviderInfo{ID: "mango-mangadex", Name: "MangaDex", Version: "1.0.0", Description: "MangaDex's API",
			Website: "https://mangadex.org", Icon: "https://mangadex.org/favicon.ico"},
		Manga: mangadata.MangaInfo{Title: "One Piece", ID: "a1c7c817-4e59-43b7-9365-09675a149a6f",
			URL: "https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f", Cover: "https://mangadex.org/covers/a1c7c817.jpg"},
		Metadata: meta,
		Name:     metadata.NameOf(meta),
	}
}()

// MangaReference is every field and function a manga name template (and its fallback)
// can use, with what each gives for a sample manga.
func MangaReference() []Ref {
	refs := make([]Ref, 0, len(mangaFields)+len(builtins)+len(Funcs))
	for _, f := range mangaFields {
		f.Example, _ = Exec("{{ "+f.Expr+" }}", sample)
		refs = append(refs, f)
	}
	for _, list := range [][]Func{builtins, Funcs} {
		for _, f := range list {
			ex, _ := Exec(f.Example, sample)
			refs = append(refs, Ref{Expr: f.Example, Description: f.Name + ": " + f.Description, Example: ex, Func: true})
		}
	}
	return refs
}

// Problem is what's wrong with a name template: Line and Col (from 1) are where, 0 when
// unknown (a parse error tells the line only).
type Problem struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	Col     int    `json:"col,omitempty"`
}

func (p *Problem) Error() string { return p.Message }

// "template: name:line[:col]: message", the name empty here
var templateErr = regexp.MustCompile(`^template: [^:]*:(\d+)(?::(\d+))?: (?:executing "[^"]*" at <[^>]*>: )?(.*)$`)

// problemOf is err as a Problem, its position split out.
func problemOf(err error) *Problem {
	msg := err.Error()
	m := templateErr.FindStringSubmatch(msg)
	if m == nil {
		return &Problem{Message: msg}
	}
	line, _ := strconv.Atoi(m[1])
	col, _ := strconv.Atoi(m[2])
	return &Problem{Message: m[3], Line: line, Col: col}
}

// CheckManga parses a manga name template and runs it on the sample manga: with its
// metadata, or without (fallback, the fallback template's case), nil when it's fine. It
// catches syntax errors, unknown fields and functions, not what a function fails on.
func CheckManga(text string, fallback bool) *Problem {
	t, err := Parse(text)
	if err != nil {
		return problemOf(err)
	}
	data := sample
	if fallback {
		data.Metadata, data.Name = nil, ""
	}
	var sb strings.Builder
	if err := t.Execute(&sb, data); err != nil {
		// a function's error (index out of range, ...) is the sample's: a manga's row tells it
		if strings.Contains(err.Error(), "error calling ") {
			return nil
		}
		return problemOf(err)
	}
	if err := fileName(sb.String()); err != nil {
		return &Problem{Message: fmt.Sprintf("for %s it gives %s", sample.Manga.Title, err)}
	}
	return nil
}

// MangaChecked is the name the manga name templates give (text, or fallbackText without
// valid metadata; empty is the saved one), with the template's error (a *Problem): the
// name is then libmangal's default. Fallback tells the fallback template was used.
func MangaChecked(text, fallbackText string, provider libmangal.ProviderInfo, manga mangadata.Manga) (name string, fallback bool, err error) {
	meta := manga.Metadata()
	data := mangaTemplateData{Provider: provider, Manga: manga.Info(), Metadata: meta}
	fallback = metadata.Validate(meta) != nil
	switch {
	case fallback && fallbackText == "":
		text = config.Download.Manga.NameTemplateFallback.Get()
	case fallback:
		text = fallbackText
	case text == "":
		text = config.Download.Manga.NameTemplate.Get()
	}
	if !fallback {
		data.Name = metadata.NameOf(meta)
	}
	t, err := Parse(text)
	if err == nil {
		var sb strings.Builder
		if err = t.Execute(&sb, data); err == nil {
			if err = fileName(sb.String()); err == nil {
				return sb.String(), fallback, nil
			}
		}
	}
	return defaults().MangaName(provider, manga), fallback, problemOf(err)
}
