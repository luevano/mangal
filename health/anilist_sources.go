package health

import (
	"context"
	"errors"
	"fmt"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// loadSourceFinds searches MangaDex for the mangas without a source by their AniList id
// (L14); the picks it saves are M3's, read again.
func (c Checker) loadSourceFinds(ctx context.Context, s *snapshot) error {
	if c.FindSources == nil {
		return errors.New("not available")
	}
	c.progress(ctx, "searching MangaDex for the mangas without a source")
	finds, err := c.FindSources(ctx, s.mangas)
	if err != nil {
		return err
	}
	s.sourceFinds = finds
	for _, f := range finds {
		if f.Err != "" {
			s.errors = append(s.errors, fmt.Sprintf("L14: manga %d %s: %s", f.Manga.ID, f.Manga.Title, f.Err))
		}
	}
	s.picks, err = c.Library.LinkPicks()
	return err
}

// L14 (network): library mangas without a source whose AniList id one MangaDex manga
// links (a summary: link them) or none does (a summary: move them by hand); several are
// M3's picks.
func checkSourcesByAniList(s *snapshot) []Finding {
	link := Finding{Severity: Info, Subject: Subject{Kind: "library", Name: "library"}, Part: "link", Network: true}
	none := Finding{Severity: Info, Subject: Subject{Kind: "library", Name: "library"}, Part: "none", Network: true}
	var ids []int64
	for _, f := range s.sourceFinds {
		m := f.Match()
		switch {
		case f.Err != "":
		case f.Elsewhere != "":
			item := Finding{Severity: Info, Subject: mangaSubject(f.Manga), Network: true,
				Message: fmt.Sprintf("its folder is under %s: MangaDex isn't linked by itself", f.Elsewhere),
				Fix: Fix{
					Steps: []Action{{Kind: ActionMove, Manga: f.Manga.ID, Provider: f.Elsewhere}},
					Note:  "search it on its folder's provider",
				}}
			if m != nil {
				item.Message = fmt.Sprintf("MangaDex %q (%s) has its AniList id %s, its folder is under %s", m.Info().Title, m.Info().ID, f.AniList, f.Elsewhere)
				item.Fix.Steps = append([]Action{{Kind: ActionMove, Manga: f.Manga.ID, Provider: f.Provider.ID, MangaID: m.Info().ID}}, item.Fix.Steps...)
				item.Fix.Note = "link it, its folder moving to MangaDex's directory, or search it on its folder's provider"
				item.Fix.Action = &Action{Kind: ActionSources, Manga: f.Manga.ID}
			}
			none.Items = append(none.Items, item)
		case len(f.Found) > 1:
		case m != nil:
			ids = append(ids, f.Manga.ID)
			link.Items = append(link.Items, Finding{Severity: Info, Subject: mangaSubject(f.Manga), Network: true,
				Message: fmt.Sprintf("MangaDex %q (%s) has its AniList id %s", m.Info().Title, m.Info().ID, f.AniList),
				Fix: Fix{
					Steps:  []Action{{Kind: ActionMove, Manga: f.Manga.ID, Provider: f.Provider.ID, MangaID: m.Info().ID}},
					Action: &Action{Kind: ActionSources, Manga: f.Manga.ID},
				}})
		default:
			none.Items = append(none.Items, Finding{Severity: Info, Subject: mangaSubject(f.Manga), Network: true,
				Message: "no MangaDex manga with AniList " + f.AniList,
				Fix: Fix{
					Steps: []Action{{Kind: ActionMove, Manga: f.Manga.ID}},
					Note:  "search it on another provider",
				}})
		}
	}
	var out []Finding
	if len(ids) != 0 {
		link.Message = fmt.Sprintf("%s without a source: MangaDex has their AniList id", stringutil.Quantify(len(ids), "manga", "mangas"))
		link.Details = []string{"each MangaDex manga links that AniList id itself; linking moves the folder to its provider directory, as library move"}
		link.Fix = Fix{Steps: []Action{{Kind: ActionSources}, {Kind: ActionFindings, Checks: []string{"L14"}}}, Note: "links them all, or list them to link each",
			Action: &Action{Kind: ActionSources, Mangas: ids}}
		out = append(out, link)
	}
	if len(none.Items) != 0 {
		none.Message = fmt.Sprintf("%s without a source not linked by themselves: no MangaDex manga with their AniList id, or their folder is another provider's", stringutil.Quantify(len(none.Items), "manga", "mangas"))
		none.Fix = Fix{Steps: []Action{{Kind: ActionFindings, Checks: []string{"L14"}}}, Note: "they work through their own ids; to link one, move it to a provider"}
		out = append(out, none)
	}
	return out
}

// sourcePick is M3's finding of a pick of MangaDex mangas linking the manga's AniList id.
func sourcePick(m storage.Manga, p storage.LinkPick) Finding {
	f := Finding{Severity: Warning, Subject: mangaSubject(m), Part: "pick-" + string(p.Source),
		Message: fmt.Sprintf("no source: %d MangaDex mangas have its AniList id %s, pick one", len(p.Candidates), p.AniList),
		Fix: Fix{Note: "pick one, or dismiss the pick if it's neither (asked again when others are found)",
			Action: &Action{Kind: ActionSources, Manga: m.ID, IDs: p.IDs()}}}
	for _, c := range p.Candidates {
		f.Details = append(f.Details, library.CandidateLine(c))
		f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionMove, Manga: m.ID, Provider: c.From, MangaID: c.ID})
	}
	f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionDismissPick, Manga: m.ID, Source: p.Source})
	return f
}
