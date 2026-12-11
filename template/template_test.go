package template

import (
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
)

func TestCeilFloorTakeChapterNumbers(t *testing.T) {
	data := struct{ Number float32 }{10.5}
	got, err := Exec(`{{ ceil .Number }} {{ floor .Number }} {{ ceil 2 }}`, data)
	if err != nil {
		t.Fatal(err)
	}
	if got != "11 10 2" {
		t.Errorf("got %q", got)
	}
	if _, err := Exec(`{{ ceil "x" }}`, nil); err == nil {
		t.Error("ceil of a string: no error")
	}
}

func TestFuncs(t *testing.T) {
	if !slices.IsSortedFunc(Funcs, func(a, b Func) int { return strings.Compare(a.Name, b.Name) }) {
		t.Error("funcs aren't sorted")
	}
	got, err := Exec(`{{ title "one piece" }}|{{ sanitize ".." }}|{{ replaceAll "a-b" "-" "_" }}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ONE PIECE|_|a_b" {
		t.Errorf("got %q", got)
	}
}

func TestGetConfig(t *testing.T) {
	got, err := Exec(`{{ getConfig "providers.filter.language" }}|{{ getConfig "nope" }}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "en|<no value>" {
		t.Errorf("got %q", got)
	}
	if _, err := Exec(`{{ getConfig "notification.discord.webhook_url" }}`, nil); err == nil {
		t.Error("secret given to the template")
	}
}

func TestConfigValidatesTemplates(t *testing.T) {
	if _, err := config.Parse(config.Download.Chapter.NameTemplate.Key, "{{ .Chapter.Number | nope }}"); err == nil {
		t.Error("unknown function: no error")
	}
	if _, err := config.Parse(config.Download.Chapter.NameTemplate.Key, "{{ .Chapter.Number | ceil }}"); err != nil {
		t.Error(err)
	}
}

func TestFallbackOnExecuteError(t *testing.T) {
	e := config.Download.Provider.NameTemplate
	old := e.Get()
	t.Cleanup(func() { _ = e.Set(old) })
	if err := e.Set("{{ ceil .Name }}"); err != nil {
		t.Fatal(err)
	}
	if got := Provider(libmangal.ProviderInfo{Name: "Manga/Site"}); got != "Manga_Site" {
		t.Errorf("got %q", got)
	}
}

// a template's output is a file name, or the default one is used
func TestNamesAreOneElement(t *testing.T) {
	key := config.Download.Provider.NameTemplate
	defer func() { _ = key.Set(key.Default) }()
	provider := libmangal.ProviderInfo{ID: "p", Name: "Prov"}
	want := defaults().ProviderName(provider)
	for _, text := range []string{"../{{ .Name }}", "a/b", "", "{{ \"\" }}", ".", ".."} {
		if err := key.Set(text); err != nil {
			t.Fatal(err)
		}
		if got := Provider(provider); got != want {
			t.Errorf("%q gave %q, want the default %q", text, got, want)
		}
	}
	if err := key.Set("{{ .Name }} x"); err != nil {
		t.Fatal(err)
	}
	if got := Provider(provider); got != "Prov x" {
		t.Errorf("got %q", got)
	}
}

type testManga struct {
	info mangadata.MangaInfo
	meta metadata.Metadata
}

func (m testManga) String() string                     { return m.info.Title }
func (m testManga) Info() mangadata.MangaInfo          { return m.info }
func (m testManga) Metadata() metadata.Metadata        { return m.meta }
func (m testManga) SetMetadata(meta metadata.Metadata) {}

// the default name template names folders as the one before it ({{ .Metadata.String }})
func TestDefaultMangaNameIsTheOldOne(t *testing.T) {
	const old = `{{ .Metadata.String | sanitize }}`
	provider := libmangal.ProviderInfo{ID: "p", Name: "Prov"}
	for _, code := range []string{"al", "mal", "mangaplus", "mangadex"} {
		meta := &mangadata.Metadata{EnglishTitle: "Re/Zero: Arc 1?", AuthorList: []string{"a"},
			DateStart: metadata.Date{Year: 2014}, PublicationStatus: metadata.StatusFinished,
			ProviderID: "100310", ProviderIDCode: code}
		if err := metadata.Validate(meta); err != nil {
			t.Fatal(err)
		}
		m := testManga{info: mangadata.MangaInfo{Title: "x", ID: "1"}, meta: meta}
		got, want := Manga(provider, m), MangaWith(old, "")(provider, m)
		if got != want || !strings.Contains(got, "100310") {
			t.Errorf("%s: %q, the old default gives %q", code, got, want)
		}
	}
}
