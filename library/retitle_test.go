package library

import (
	"maps"
	"testing"

	"github.com/luevano/libmangal/mangadata"
)

type titledChapter struct{ info mangadata.ChapterInfo }

func (c *titledChapter) String() string              { return c.info.Title }
func (c *titledChapter) Info() mangadata.ChapterInfo { return c.info }
func (c *titledChapter) Volume() mangadata.Volume    { return nil }

// a title that's only the number gives way to one that says more
func TestChapterTitles(t *testing.T) {
	var chapters []mangadata.Chapter
	for _, info := range []mangadata.ChapterInfo{{Number: 1, Title: "Chapter 1"}, {Number: 1, Title: "Precious Moonlit Evening"}, {Number: 1, Title: "Later"},
		{Number: 2, Title: "Ch. 2"}, {Number: 3}, {Number: 3, Title: "Three"}, {Number: 4, Title: "Chapter 4.5"}, {Number: 4, Title: "x"}} {
		chapters = append(chapters, &titledChapter{info})
	}
	want := map[float32]string{1: "Precious Moonlit Evening", 2: "Ch. 2", 3: "Three", 4: "Chapter 4.5"}
	if got := ChapterTitles(chapters); !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// MANGA-68: "Zero/First Battle" became "Chapter 68" (mangapill), "# 68" (weebcentral)
func TestRetitlesNeverWithOnlyTheNumber(t *testing.T) {
	for _, title := range []string{"Chapter 68", "chapter 68", "Ch. 68", "Ch.68", "Chap. 68", "# 68", "#68", "Episode 68",
		"Ep. 68", "68", "Chapter 68:", "Capítulo 68", "Cap. 68", "Chapitre 68", "Kapitel 68", "Capitolo 68", "Глава 68",
		"Bölüm 68", "Chương 68", "第68話", "第68话", "第68章", "68화"} {
		if !onlyNumber(title, 68) {
			t.Errorf("%q isn't only the number", title)
		}
		if retitles("Zero/First Battle", title, 68) {
			t.Errorf("%q replaces a real title", title)
		}
	}
	for _, c := range []struct {
		current, title string
		want           bool
	}{
		{"", "Chapter 68", true},
		{"Ch. 68", "Chapter 68", true},
		{"Chapter 68", "Zero/First Battle", true},
		{"Zero/First Battle", "Zero / First Battle", true},
		{"Zero/First Battle", "Zero/First Battle", false},
		{"Zero/First Battle", "", false},
		{"Zero/First Battle", "Chapter 68.5", true},
		{"Zero/First Battle", "68 Days Later", true},
	} {
		if got := retitles(c.current, c.title, 68); got != c.want {
			t.Errorf("retitles(%q, %q) = %v, want %v", c.current, c.title, got, c.want)
		}
	}
}

func TestSetComicInfoTitle(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<ComicInfo>\n  <Title>Old</Title>\n  <Number>1</Number>\n</ComicInfo>", "<ComicInfo>\n  <Title>A &amp; B</Title>\n  <Number>1</Number>\n</ComicInfo>"},
		{"<ComicInfo><Title/><Number>1</Number></ComicInfo>", "<ComicInfo><Title>A &amp; B</Title><Number>1</Number></ComicInfo>"},
		{"<?xml version=\"1.0\"?>\n<ComicInfo a=\"1\">\n  <Number>1</Number>\n</ComicInfo>", "<?xml version=\"1.0\"?>\n<ComicInfo a=\"1\">\n  <Title>A &amp; B</Title>\n  <Number>1</Number>\n</ComicInfo>"},
		// a nested Title isn't the book's
		{"<ComicInfo><Pages><Title>x</Title></Pages></ComicInfo>", "<ComicInfo>\n  <Title>A &amp; B</Title><Pages><Title>x</Title></Pages></ComicInfo>"},
	} {
		got, err := setComicInfoElement([]byte(c.in), ComicInfoField{"Title", func(string) string { return "A & B" }})
		if err != nil || string(got) != c.want {
			t.Errorf("%q:\n%s %v", c.in, got, err)
		}
	}
	if _, err := setComicInfoElement([]byte("not xml <"), ComicInfoField{"Title", func(string) string { return "x" }}); err == nil {
		t.Error("no error for broken xml")
	}
}

func TestSetComicInfoNotes(t *testing.T) {
	o := Origin{Provider: "p", TitleProvider: "t", TitleMangaID: "1"}
	set := func(notes string) string { return SetNotesLine(notes, o) }
	for _, c := range []struct{ in, want string }{
		{"<ComicInfo>\n  <Title>A</Title>\n  <Notes>by me &amp; you\n\nfooter</Notes>\n</ComicInfo>",
			"<ComicInfo>\n  <Title>A</Title>\n  <Notes>mangal: provider=p title_provider=t title_manga_id=1&#xA;&#xA;by me &amp; you&#xA;&#xA;footer</Notes>\n</ComicInfo>"},
		{"<ComicInfo>\n  <Title>A</Title>\n  <Summary>s</Summary>\n  <Year>1</Year>\n</ComicInfo>",
			"<ComicInfo>\n  <Title>A</Title>\n  <Summary>s</Summary>\n  <Notes>mangal: provider=p title_provider=t title_manga_id=1</Notes>\n  <Year>1</Year>\n</ComicInfo>"},
	} {
		got, err := setComicInfoElement([]byte(c.in), ComicInfoField{"Notes", set})
		if err != nil || string(got) != c.want {
			t.Errorf("%q:\n%s %v", c.in, got, err)
		}
	}
}
