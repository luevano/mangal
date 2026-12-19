package health

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// backupCodes are the sources M2 fills, in the order they're shown.
var backupCodes = []metadata.IDCode{metadata.IDCodeKitsu, metadata.IDCodeMyAnimeList, metadata.IDCodeMangaUpdates}

// linked are the ids each library manga is linked to (a binding or its own), by source.
func (s *snapshot) linked() map[int64]library.Links {
	out := make(map[int64]library.Links, len(s.mangas))
	for _, m := range s.mangas {
		links := library.Links{}
		for _, src := range library.LinkInfoOf(m, s.sourceBindings(m), nil).Sources {
			if src.Linked() {
				links[src.Code] = src.Current()
			}
		}
		out[m.ID] = links
	}
	return out
}

// adoptedIssue is what the id check found wrong with the manga's linked id of the source;
// the ids it had before (M3's) aren't.
func (s *snapshot) adoptedIssue(m storage.Manga, code metadata.IDCode) (library.IDCheck, bool) {
	for _, ch := range s.idChecks {
		if ch.Manga.ID != m.ID || ch.ID.Code != code || (ch.Issue != library.IDNotFound && ch.Issue != library.IDMismatch) {
			continue
		}
		src := library.LinkInfoOf(m, s.sourceBindings(m), nil).Source(code)
		if src.Linked() && src.Current() == ch.ID.Raw {
			return ch, true
		}
	}
	return library.IDCheck{}, false
}

// loadIDChecks checks the ids of the adopted folders.
func (c Checker) loadIDChecks(ctx context.Context, s *snapshot) error {
	if c.IDCheck == nil {
		return errors.New("not available")
	}
	var err error
	s.idChecks, err = c.IDCheck(ctx, s.mangas)
	return err
}

// loadFromMAL looks up the AniList ids of the MyAnimeList ids of the mangas M1 has no
// suggestion for.
func (c Checker) loadFromMAL(ctx context.Context, s *snapshot) error {
	byMAL := map[int][]int64{}
	var ids []int
	for _, m := range s.mangas {
		if linked, suggest, _ := s.anilistSuggestion(m); linked || suggest != "" {
			continue
		}
		mal := library.LinkInfoOf(m, s.sourceBindings(m), nil).Source(metadata.IDCodeMyAnimeList)
		n, err := strconv.Atoi(mal.Current())
		if !mal.Linked() || err != nil || n <= 0 {
			continue
		}
		if _, ok := byMAL[n]; !ok {
			ids = append(ids, n)
		}
		byMAL[n] = append(byMAL[n], m.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	c.progress(ctx, fmt.Sprintf("looking up the AniList ids of %s", stringutil.Quantify(len(ids), "MyAnimeList id", "MyAnimeList ids")))
	found, err := c.AnilistFromMAL(ctx, ids)
	if err != nil {
		return err
	}
	for mal, al := range found {
		for _, id := range byMAL[mal] {
			s.fromMAL[id] = strconv.Itoa(al)
		}
	}
	return nil
}

// loadBackups looks up the backup ids of the mangas linked to AniList (a right id) that
// M2 fills (no Kitsu id, or no MyAnimeList id when it suggests those) or whose Kitsu id
// M5 found wrong.
func (c Checker) loadBackups(ctx context.Context, s *snapshot) error {
	if c.Backups == nil {
		return errors.New("not available")
	}
	var todo []storage.Manga
	for _, m := range s.mangas {
		info := library.LinkInfoOf(m, s.sourceBindings(m), nil)
		if !info.Source(metadata.IDCodeAnilist).Linked() {
			continue
		}
		if _, wrong := s.adoptedIssue(m, metadata.IDCodeAnilist); wrong {
			continue
		}
		need := s.running["M2"] && (!info.Source(metadata.IDCodeKitsu).Linked() || s.mal && !info.Source(metadata.IDCodeMyAnimeList).Linked())
		if _, wrong := s.adoptedIssue(m, metadata.IDCodeKitsu); wrong && s.running["M5"] {
			need = true
		}
		if need {
			todo = append(todo, m)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	c.progress(ctx, fmt.Sprintf("looking up the backup ids of %s", stringutil.Quantify(len(todo), "manga", "mangas")))
	backups, err := c.Backups(ctx, todo)
	if err != nil {
		return err
	}
	for _, b := range backups {
		s.backups[b.Manga.ID] = b
	}
	return nil
}

// backupLinks are the links the backup fills that M2 suggests.
func (s *snapshot) backupLinks(b library.Backup) library.Links {
	links := library.Links{}
	for code, id := range b.Fill {
		if code == metadata.IDCodeKitsu || code == metadata.IDCodeMangaUpdates || code == metadata.IDCodeMyAnimeList && s.mal {
			links[code] = id
		}
	}
	return links
}

// linksArgs are the args of a message naming the links ({links}): "Kitsu 1", or "Kitsu 1
// and MyAnimeList 2" (and a third) as its own message (links_code).
func linksArgs(links library.Links) map[string]string {
	var parts []string
	for _, code := range backupCodes {
		if id, ok := links[code]; ok {
			parts = append(parts, linkNames[code]+" "+id)
		}
	}
	switch len(parts) {
	case 2:
		return nestedArg("links", i18n.Msg{Code: "health.message.part.two_links", Args: map[string]string{"first": parts[0], "second": parts[1]}})
	case 3:
		return nestedArg("links", i18n.Msg{Code: "health.message.part.three_links", Args: map[string]string{"first": parts[0], "second": parts[1], "third": parts[2]}})
	}
	return map[string]string{"links": strings.Join(parts, " and ")}
}

func backupsMessage(n int) map[string]string {
	return map[string]string{"n": strconv.Itoa(n)}
}

// M2 (network): library mangas linked to AniList without a Kitsu (or MyAnimeList) id,
// with the ids AniList, their MangaDex sources and Kitsu's mappings give: one summary,
// an item per manga.
func checkBackups(s *snapshot) []Finding {
	summary := Finding{Severity: Info, Subject: Subject{Kind: "library", Name: "library"}, Network: true}
	var ids []int64
	noKitsu := 0
	for _, m := range s.mangas {
		b, ok := s.backups[m.ID]
		if !ok {
			continue
		}
		if b.NoKitsu {
			noKitsu++
		}
		links := s.backupLinks(b)
		if len(links) == 0 {
			continue
		}
		ids = append(ids, m.ID)
		item := Finding{Severity: Info, Subject: mangaSubject(m), Network: true,
			MessageCode: "health.message.can_get", MessageArgs: linksArgs(links),
			Fix: Fix{
				Steps:  []Action{{Kind: ActionBackups, Manga: m.ID, Links: links}},
				Action: &Action{Kind: ActionBackups, Manga: m.ID, Links: links},
			}}
		item.detail("health.detail.linked_to_anilist", map[string]string{"anilist": b.AniList})
		summary.Items = append(summary.Items, item)
	}
	if len(ids) == 0 {
		return nil
	}
	slices.SortStableFunc(summary.Items, func(a, b Finding) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Subject.Name), strings.ToLower(b.Subject.Name)), cmp.Compare(a.Subject.ID, b.Subject.ID))
	})
	for i, item := range summary.Items {
		ids[i] = item.Subject.ID
	}
	summary.say("health.message.backups", backupsMessage(len(ids)))
	summary.detail("health.detail.backups_from", nil)
	if noKitsu != 0 {
		summary.detail("health.detail.no_kitsu", map[string]string{"n": strconv.Itoa(noKitsu)})
	}
	summary.Fix = Fix{Steps: []Action{{Kind: ActionFindings, Checks: []string{"M2"}, Network: true}}, NoteCode: "health.note.list_set_each",
		Action: &Action{Kind: ActionBackups, Mangas: ids}}
	if s.mal {
		summary.Fix.Steps = append([]Action{{Kind: ActionBackups}}, summary.Fix.Steps...)
		summary.Fix.NoteCode = "health.note.fills_all_list_set"
	}
	return []Finding{summary}
}

// keepBackups is M2's summary with the items whose manga still has no id of one of their
// links, false when none is left.
func keepBackups(f Finding, links map[int64]library.Links) (Finding, bool) {
	if links == nil {
		return f, false
	}
	var items []Finding
	var ids []int64
	for _, item := range f.Items {
		a := item.Fix.Action
		if a == nil {
			continue
		}
		still := library.Links{}
		for code, id := range a.Links {
			if links[a.Manga][code] == "" {
				still[code] = id
			}
		}
		if len(still) == 0 {
			continue
		}
		if len(still) != len(a.Links) {
			action := *a
			action.Links = still
			item.Fix.Action = &action
			item.say("health.message.can_get", linksArgs(still))
			item.Fix.Steps = []Action{action}
		}
		items, ids = append(items, item), append(ids, a.Manga)
	}
	if len(items) == 0 {
		return f, false
	}
	f.Items = items
	f.say("health.message.backups", backupsMessage(len(items)))
	if f.Fix.Action != nil {
		action := *f.Fix.Action
		action.Mangas = ids
		f.Fix.Action = &action
	}
	return f, true
}

// M5 (network): the ids of adopted folders (no .libmangal.json: a scan guessed them,
// nothing checked them) their source doesn't know or whose manga isn't like the folder's
// (library.IDChecker), with the id an AniList search or the backups give.
func checkAdoptedIDs(s *snapshot) []Finding {
	var out []Finding
	byID := map[int64]storage.Manga{}
	for _, m := range s.mangas {
		byID[m.ID] = m
	}
	var seen []string
	for _, ch := range s.idChecks {
		m, ok := byID[ch.Manga.ID]
		if !ok {
			continue
		}
		code := ch.ID.Code
		if _, ok := s.adoptedIssue(m, code); !ok || slices.Contains(seen, fmt.Sprint(m.ID, code)) {
			continue
		}
		seen = append(seen, fmt.Sprint(m.ID, code))
		name, raw := linkNames[code], ch.ID.Raw
		f := Finding{Severity: Warning, Subject: mangaSubject(m), Part: string(code) + "/" + raw, Network: true}
		f.detail("health.detail.adopted_unchecked", nil)
		if ch.Issue == library.IDNotFound {
			f.say("health.message.id_not_found", map[string]string{"site": name, "id": raw})
		} else {
			f.say("health.message.id_not_like_title", map[string]string{"site": name, "id": raw, "title": ch.Metadata.Title(), "score": fmt.Sprintf("%.2f", ch.Score)})
		}
		var suggest string
		var from i18n.Msg
		switch code {
		case metadata.IDCodeAnilist:
			if match, ok := s.anilist[m.ID]; ok && !match.Bad() && match.Metadata.ID().Raw != raw {
				suggest = match.Metadata.ID().Raw
				from = i18n.Msg{Code: "health.detail.anilist_found", Args: map[string]string{"anilist": suggest, "title": match.Metadata.Title(), "score": fmt.Sprintf("%.2f", match.Score)}}
			}
		default:
			if b, ok := s.backups[m.ID]; ok {
				for _, cf := range b.Conflicts {
					if cf.Code == code && cf.New != raw {
						suggest = cf.New
						from = i18n.Msg{Code: "health.detail.anilist_gives", Args: map[string]string{"anilist": b.AniList, "site": name, "site_id": cf.New}}
					}
				}
			}
		}
		remove := Action{Kind: ActionUnlink, Manga: m.ID, Source: code}
		if suggest != "" {
			f.detailMsg(from)
			f.Fix.Steps = []Action{{Kind: ActionLink, Manga: m.ID, Source: code, IDs: []string{suggest}}, remove}
			f.Fix.NoteCode, f.Fix.NoteArgs = "health.note.link_or_remove", map[string]string{"suggested": suggest}
			f.Fix.Action = &Action{Kind: ActionLink, Manga: m.ID, Source: code, IDs: []string{suggest}}
		} else {
			f.Fix.Steps = []Action{{Kind: ActionLink, Manga: m.ID, Source: code}, remove}
			f.Fix.NoteCode = "health.note.search_right_remove_wrong"
		}
		out = append(out, f)
	}
	return out
}
