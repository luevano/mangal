package health

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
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
				MessageCode: "health.message.folder_elsewhere", MessageArgs: map[string]string{"provider": f.Elsewhere},
				Fix: Fix{
					Steps:    []Action{{Kind: ActionMove, Manga: f.Manga.ID, Provider: f.Elsewhere}},
					NoteCode: "health.note.search_folder_provider",
				}}
			if m != nil {
				item.say("health.message.mangadex_has_anilist_elsewhere", map[string]string{"title": m.Info().Title, "id": m.Info().ID, "anilist": f.AniList, "provider": f.Elsewhere})
				item.Fix.Steps = append([]Action{{Kind: ActionMove, Manga: f.Manga.ID, Provider: f.Provider.ID, MangaID: m.Info().ID}}, item.Fix.Steps...)
				item.Fix.NoteCode = "health.note.link_or_search_folder_provider"
				item.Fix.Action = &Action{Kind: ActionSources, Manga: f.Manga.ID}
			}
			none.Items = append(none.Items, item)
		case len(f.Found) > 1:
		case m != nil:
			ids = append(ids, f.Manga.ID)
			link.Items = append(link.Items, Finding{Severity: Info, Subject: mangaSubject(f.Manga), Network: true,
				MessageCode: "health.message.mangadex_has_anilist", MessageArgs: map[string]string{"title": m.Info().Title, "id": m.Info().ID, "anilist": f.AniList},
				Fix: Fix{
					Steps:  []Action{{Kind: ActionMove, Manga: f.Manga.ID, Provider: f.Provider.ID, MangaID: m.Info().ID}},
					Action: &Action{Kind: ActionSources, Manga: f.Manga.ID},
				}})
		default:
			none.Items = append(none.Items, Finding{Severity: Info, Subject: mangaSubject(f.Manga), Network: true,
				MessageCode: "health.message.no_mangadex_with_anilist", MessageArgs: map[string]string{"anilist": f.AniList},
				Fix: Fix{
					Steps:    []Action{{Kind: ActionMove, Manga: f.Manga.ID}},
					NoteCode: "health.note.search_another_provider",
				}})
		}
	}
	var out []Finding
	if len(ids) != 0 {
		link.say("health.message.without_provider_mangadex_has", map[string]string{"n": strconv.Itoa(len(ids))})
		link.Details = []string{"each MangaDex manga links that AniList id itself; linking moves the folder to its provider directory, as library move"}
		link.Fix = Fix{Steps: []Action{{Kind: ActionSources}, {Kind: ActionFindings, Checks: []string{"L14"}}}, NoteCode: "health.note.links_all_list_link",
			Action: &Action{Kind: ActionSources, Mangas: ids}}
		out = append(out, link)
	}
	if len(none.Items) != 0 {
		none.say("health.message.without_provider_not_linked", map[string]string{"n": strconv.Itoa(len(none.Items))})
		none.Fix = Fix{Steps: []Action{{Kind: ActionFindings, Checks: []string{"L14"}}}, NoteCode: "health.note.own_ids_move_to_link"}
		out = append(out, none)
	}
	return out
}

// sourcePick is M3's finding of a pick of MangaDex mangas linking the manga's AniList id.
func sourcePick(m storage.Manga, p storage.LinkPick) Finding {
	f := Finding{Severity: Warning, Subject: mangaSubject(m), Part: "pick-" + string(p.Source),
		MessageCode: "health.message.provider_pick", MessageArgs: map[string]string{"n": strconv.Itoa(len(p.Candidates)), "anilist": p.AniList},
		Fix: Fix{NoteCode: "health.note.pick_dismiss_pick_s",
			Action: &Action{Kind: ActionSources, Manga: m.ID, IDs: p.IDs()}}}
	for _, c := range p.Candidates {
		f.Details = append(f.Details, library.CandidateLine(c))
		f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionMove, Manga: m.ID, Provider: c.From, MangaID: c.ID})
	}
	f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionDismissPick, Manga: m.ID, Source: p.Source})
	return f
}
