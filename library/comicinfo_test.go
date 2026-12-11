package library

import "testing"

// several fields at once: changed in place, added in the schema's order, removed with
// their line, a missing one left out stays out
func TestSetComicInfoFields(t *testing.T) {
	in := "<ComicInfo>\n  <Title>T</Title>\n  <Series>Old</Series>\n  <Number>1</Number>\n  <Publisher>P</Publisher>\n  <Web>w</Web>\n</ComicInfo>"
	want := "<ComicInfo>\n  <Title>T</Title>\n  <Series>New &amp; Co</Series>\n  <Number>1</Number>\n  <Writer>W</Writer>\n  <Web>w</Web>\n</ComicInfo>"
	to := func(s string) func(string) string { return func(string) string { return s } }
	got, err := setComicInfo([]byte(in), []ComicInfoField{{"Series", to("New & Co")}, {"Writer", to("W")}, {"Publisher", to("")}, {"Tags", to("")}})
	if err != nil || string(got) != want {
		t.Errorf("got\n%s %v", got, err)
	}
	texts, err := comicInfoTexts(got)
	if err != nil || texts["Series"] != "New & Co" || texts["Writer"] != "W" || texts["Publisher"] != "" {
		t.Errorf("texts %v %v", texts, err)
	}
}
