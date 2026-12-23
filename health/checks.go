package health

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// checks are every check, in the order they run.
var checks = []check{
	{id: "W1", category: Watches, needs: []part{partWatches}, run: checkRelink},
	{id: "W2", category: Watches, needs: []part{partWatches, partLibrary}, run: checkLibraryIssue},
	{id: "W3", category: Watches, needs: []part{partWatches}, run: checkPaused},
	{id: "W4", category: Watches, needs: []part{partWatches}, run: checkFailing},
	{id: "W5", category: Watches, needs: []part{partWatches}, run: checkStale},
	{id: "W6", category: Watches, needs: []part{partWatches}, run: checkProviderMissing},
	{id: "W7", category: Watches, needs: []part{partWatches}, wants: []part{partProbes}, run: checkProviderFailing},
	{id: "W8", category: Watches, needs: []part{partWatches}, run: checkWatchOldID},
	{id: "W9", category: Watches, needs: []part{partWatches}, run: checkSchedule},
	{id: "W10", category: Watches, needs: []part{partWatches, partLibrary}, run: checkNotWatched},
	{id: "W11", category: Watches, needs: []part{partWatches, partLibrary}, run: checkWatchedTwice},
	{id: "W12", category: Watches, needs: []part{partWatches, partLibrary, partChapters}, run: checkNewChapters, network: true},
	{id: "W13", category: Watches, needs: []part{partWatches, partLibrary}, run: checkOldSiteWatches},
	{id: "W14", category: Watches, needs: []part{partWatches}, wants: []part{partLibrary}, run: checkHoldSuggested},
	{id: "W15", category: Watches, needs: []part{partWatches}, wants: []part{partLibrary, partChapters}, run: checkCoverage},
	{id: "W16", category: Watches, needs: []part{partWatches}, run: checkHoldConflict},
	{id: "W17", category: Watches, needs: []part{partStatus}, run: checkOverdue},
	{id: "G1", category: Gaps, needs: []part{partLibrary, partWatches}, run: checkGaps},
	{id: "G2", category: Gaps, needs: []part{partLibrary, partWatches, partChapters}, run: checkGapsConfirmed, network: true},
	{id: "G3", category: Gaps, needs: []part{partWatches}, run: checkRetry},
	{id: "M1", category: Metadata, needs: []part{partLibrary}, wants: []part{partWatches, partSearch}, run: checkNoAnilist},
	{id: "M2", category: Metadata, needs: []part{partLibrary, partBackups}, wants: []part{partIDChecks}, run: checkBackups, network: true},
	{id: "M3", category: Metadata, needs: []part{partLibrary}, wants: []part{partFS}, run: checkDisagreements},
	{id: "M4", category: Metadata, needs: []part{partLibrary, partFS}, run: checkBrokenMarkers},
	{id: "M5", category: Metadata, needs: []part{partLibrary, partIDChecks}, wants: []part{partSearch, partBackups}, run: checkAdoptedIDs, network: true},
	{id: "M6", category: Metadata, needs: []part{partLibrary}, wants: []part{partWatches}, run: checkDuplicates},
	{id: "L1", category: Library, needs: []part{partLibrary, partFS}, run: checkMissing},
	{id: "L2", category: Library, needs: []part{partLibrary, partFS}, run: checkUnmarked},
	{id: "L3", category: Library, needs: []part{partOldIDs}, run: checkOldIDs},
	{id: "L4", category: Library, needs: []part{partLibrary, partRenames}, run: checkProviderDirs},
	{id: "L5", category: Library, needs: []part{partLibrary, partRenames}, run: checkFolderNames},
	{id: "L6", category: Library, needs: []part{partFS}, run: checkTrash},
	{id: "L7", category: Library, needs: []part{partLibrary}, run: checkUninstalled},
	{id: "L8", category: Library, needs: []part{partLibrary}, wants: []part{partFS}, run: checkEmpty},
	{id: "L9", category: Library, needs: []part{partLibrary, partFS}, run: checkUntracked},
	{id: "L10", category: Library, needs: []part{partLibrary}, wants: []part{partWatches}, run: checkOldSiteSources},
	{id: "L11", category: Library, needs: []part{partLibrary, partSources}, wants: []part{partWatches}, run: checkSourceGone, network: true},
	{id: "L12", category: Library, needs: []part{partLibrary}, run: checkChapterRecords},
	{id: "L13", category: Library, needs: []part{partLibrary}, run: checkUnattached},
	{id: "L14", category: Library, needs: []part{partLibrary, partSourceFinds}, run: checkSourcesByAniList, network: true},
	{id: "L15", category: Library, needs: []part{partLibrary}, run: checkGoneChapters},
	{id: "L16", category: Library, needs: []part{partLibrary, partFS}, run: checkOrphanVersions},
	{id: "A1", category: Global, needs: []part{partAccounts}, wants: []part{partWatches}, run: checkAccounts},
	{id: "A2", category: Global, needs: []part{partLibrary, partProbes}, wants: []part{partWatches}, run: checkProviders, network: true},
	{id: "A3", category: Global, needs: []part{partConfig}, run: checkConfig},
	{id: "A4", category: Global, needs: []part{partStatus}, run: checkDisks},
	{id: "A5", category: Global, needs: []part{partStatus}, run: checkWAL},
	{id: "A6", category: Global, needs: []part{partStatus}, run: checkProviderErrors},
	{id: "A7", category: Global, needs: []part{partStatus}, run: checkJobs},
	{id: "A8", category: Global, needs: []part{partStatus}, run: checkFlareSolverr},
}

// W1: watches whose manga id may be wrong, the scheduler skips them.
func checkRelink(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if !w.NeedsRelink {
			continue
		}
		reason := relinkArgs(w.RelinkReason)
		if w.RelinkKind == storage.RelinkProvider {
			out = append(out, Finding{Severity: Error, Subject: watchSubject(w),
				MessageCode: "health.message.needs_new_provider", MessageArgs: reason,
				Fix: Fix{
					Steps:    []Action{{Kind: ActionRelink, Watch: w.ID}, {Kind: ActionHold, Watch: w.ID}},
					NoteCode: "health.note.relink_most_chapters",
				}})
			continue
		}
		f := Finding{Severity: Error, Subject: watchSubject(w),
			MessageCode: "health.message.needs_relink", MessageArgs: reason,
			Fix: Fix{
				Steps:    []Action{{Kind: ActionRelink, Watch: w.ID, Provider: w.Provider}},
				NoteCode: "health.note.search_title_on", NoteArgs: map[string]string{"provider": w.Provider},
			}}
		if m, src, ok := s.libraryElsewhere(w); ok {
			f.detail("health.detail.library_manga_on", map[string]string{"manga": strconv.FormatInt(m.ID, 10), "title": m.Title, "provider": src.Provider, "path": s.rel(m.Path())})
			f.Fix.Steps = []Action{relinkStep(w, src), f.Fix.Steps[0]}
			f.Fix.NoteCode = "health.note.relink_library_or_search"
		}
		out = append(out, f)
	}
	return out
}

// libraryElsewhere is the library manga of a watch in another provider's directory, with
// the source of it a re-link can use (installed, a real manga id).
func (s *snapshot) libraryElsewhere(w watch.Watch) (storage.Manga, storage.Source, bool) {
	if !w.LibraryElsewhere {
		return storage.Manga{}, storage.Source{}, false
	}
	match := storage.MatchLibrary(s.mangas, s.providerInfo(w.Provider), w.MangaID, storage.BindingIDs(w.Bindings), s.providerDirs)
	if !match.Elsewhere {
		return storage.Manga{}, storage.Source{}, false
	}
	src, ok := installedSource(s, match.Manga)
	return match.Manga, src, ok
}

func relinkStep(w watch.Watch, src storage.Source) Action {
	return Action{Kind: ActionRelink, Watch: w.ID, Provider: src.Provider, MangaID: src.MangaID}
}

// W2: watches without their library manga: elsewhere (move it), downloads not in the
// library (scan), or nothing matching yet (a note).
func checkLibraryIssue(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		switch {
		case w.LibraryElsewhere && w.NeedsRelink:
			// W1 has it: its manga id may be wrong, a library move would take it over
			f := Finding{Severity: Info, Subject: watchSubject(w), MessageCode: "health.message.relink_first", MessageArgs: issueArgs(w),
				Fix: Fix{Steps: []Action{{Kind: ActionRelink, Watch: w.ID, Provider: w.Provider}},
					NoteCode: "health.note.relink_then_move"}}
			if m, src, ok := s.libraryElsewhere(w); ok {
				f.detail("health.detail.library_manga_on", map[string]string{"manga": strconv.FormatInt(m.ID, 10), "title": m.Title, "provider": src.Provider, "path": s.rel(m.Path())})
				f.Fix.Steps = []Action{relinkStep(w, src)}
				f.Fix.NoteCode = "health.note.relinks_to_library_source"
			}
			out = append(out, f)
		case w.LibraryElsewhere:
			f := Finding{Severity: Error, Subject: watchSubject(w), MessageCode: "health.message.not_in_library_not_checked", MessageArgs: issueArgs(w)}
			match := storage.MatchLibrary(s.mangas, s.providerInfo(w.Provider), w.MangaID, storage.BindingIDs(w.Bindings), s.providerDirs)
			if match.Elsewhere && !strings.HasPrefix(w.MangaID, storage.PlaceholderPrefix) {
				f.detail("health.detail.library_manga_at", map[string]string{"manga": strconv.FormatInt(match.Manga.ID, 10), "title": match.Manga.Title, "path": s.rel(match.Manga.Path())})
				f.Fix.Steps = []Action{{Kind: ActionMove, Manga: match.Manga.ID, Provider: w.Provider, MangaID: w.MangaID}}
				f.Fix.NoteCode = "health.note.moves_library_manga_watch"
			}
			out = append(out, f)
		case w.LibraryIssue != "":
			out = append(out, Finding{Severity: Error, Subject: watchSubject(w),
				MessageCode: "health.message.not_in_library_not_scheduled", MessageArgs: issueArgs(w),
				Fix: Fix{
					Steps:    []Action{{Kind: ActionScan}, {Kind: ActionCheck, Watch: w.ID}},
					NoteCode: "health.note.scan_finds_moved_folders",
				}})
		case w.LibraryNote != "" && w.LibraryManga == 0 && !w.NeedsRelink && !w.ProviderMissing:
			f := Finding{Severity: Info, Subject: watchSubject(w), Message: w.LibraryNote, MessageCode: w.LibraryNoteCode, MessageArgs: w.LibraryNoteArgs}
			if len(w.Bindings) == 0 {
				f.Fix = Fix{Steps: []Action{{Kind: ActionEdit, Watch: w.ID, Key: EditAnilistID}},
					NoteCode: "health.note.anilist_finds_library_manga"}
			} else {
				f.Fix.NoteCode = "health.note.first_check_downloads_into"
			}
			out = append(out, f)
		}
	}
	return out
}

// W3: paused watches, those on hold with their mark.
func checkPaused(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if w.Enabled {
			continue
		}
		if w.Hold != "" {
			f := Finding{Severity: Info, Subject: watchSubject(w)}
			f.say("health.message.hold", holdArgs(map[string]string{}, w.Hold))
			if status := library.StatusLabel(w.Status); status != "" {
				f.say("health.message.hold_status", library.StatusArgs(holdArgs(map[string]string{}, w.Hold), w.Status))
			}
			f.Fix = Fix{Steps: []Action{{Kind: ActionHold, Watch: w.ID}, {Kind: ActionCheck, Watch: w.ID, Gaps: true}},
				NoteCode: "health.note.clearing_hold_resumes_check",
				Action:   &Action{Kind: ActionHold, Watch: w.ID}}
			out = append(out, f)
			continue
		}
		out = append(out, Finding{Severity: Info, Subject: watchSubject(w), MessageCode: "health.message.paused",
			Fix: Fix{Steps: []Action{{Kind: ActionResume, Watch: w.ID}},
				Action: &Action{Kind: ActionResume, Watch: w.ID}}})
	}
	return out
}

// W4: watches whose last checks failed; backing off (checked less often) is an error.
func checkFailing(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if w.Failures == 0 || !w.Enabled {
			continue
		}
		f := Finding{Severity: Warning, Subject: watchSubject(w),
			Fix: Fix{
				Steps:    []Action{{Kind: ActionCheck, Watch: w.ID}, {Kind: ActionLog, Watch: w.ID}, {Kind: ActionRelink, Watch: w.ID, Provider: w.Provider}},
				NoteCode: "health.note.check_now_see_checks",
			}}
		f.say("health.message.last_checks_failed", map[string]string{"n": strconv.Itoa(w.Failures)})
		if s.backoff > 0 && w.Failures >= s.backoff {
			f.Severity = Error
			f.say("health.message.last_checks_failed_backoff", map[string]string{"n": strconv.Itoa(w.Failures)})
		}
		if w.LastError != "" {
			f.detail("health.detail.last_error", map[string]string{"error": w.LastError})
		}
		out = append(out, f)
	}
	return out
}

// W5: enabled watches without a new chapter for a long time (as watch.Service.Stale).
func checkStale(s *snapshot) []Finding {
	var out []Finding
	cutoff := s.now.Add(-s.staleAfter)
	for _, w := range s.watches {
		if !w.Enabled || w.NeedsRelink || w.ProviderMissing || w.WaitingFor != "" || s.suggestedHold(w) != "" {
			// W14 suggests the hold of those AniList says aren't publishing
			continue
		}
		status := library.StatusLabel(w.Status)
		last, what := w.LastNewAt, "health.message.no_new_chapter_since"
		if status != "" {
			what = "health.message.no_new_chapter_since_status"
		}
		if last.IsZero() {
			last, what = w.Added, "health.message.no_new_chapter_since_added"
			if status != "" {
				what = "health.message.no_new_chapter_since_added_status"
			}
		}
		if !last.Before(cutoff) {
			continue
		}
		days := int(s.now.Sub(last) / (24 * time.Hour))
		mark := storage.HoldHiatus
		args := library.StatusArgs(map[string]string{"date": last.Format(time.DateOnly), "n": strconv.Itoa(days)}, w.Status)
		f := Finding{Severity: Info, Subject: watchSubject(w), MessageCode: what, MessageArgs: args,
			Fix: Fix{
				Steps:    []Action{{Kind: ActionHold, Watch: w.ID, Mark: mark}, {Kind: ActionRelink, Watch: w.ID, Provider: w.Provider}},
				NoteCode: "health.note.hiatus_ended_put_hold",
				Action:   &Action{Kind: ActionHold, Watch: w.ID, Mark: mark},
			}}
		out = append(out, f)
	}
	return out
}

// holdTolerance is how many chapters short of AniList's count the library may be and
// still count as complete: sites number a bit differently.
const holdTolerance = 5

// chapterCounts are the last downloaded chapter of the watch's library manga and AniList's
// chapter count of it, each 0 when unknown.
func (s *snapshot) chapterCounts(w watch.Watch) (last float32, total int) {
	id := s.watchedManga(w)
	i := slices.IndexFunc(s.mangas, func(m storage.Manga) bool { return m.ID == id })
	if i < 0 {
		return 0, 0
	}
	if have := s.numbers[id]; len(have) != 0 {
		last = have[len(have)-1]
	}
	al := library.LinkInfoOf(s.mangas[i], s.sourceBindings(s.mangas[i]), nil).Source(metadata.IDCodeAnilist)
	if n, err := strconv.Atoi(al.Current()); err == nil && s.chapterTotal != nil {
		total = s.chapterTotal(n)
	}
	return last, total
}

// suggestedHold is watch.SuggestedHold of the watch's status, "" too when the library is
// clearly short of AniList's chapter count: the status is the original's, a translation
// can be far behind it.
func (s *snapshot) suggestedHold(w watch.Watch) string {
	mark := watch.SuggestedHold(w.Status)
	if last, total := s.chapterCounts(w); mark != "" && total != 0 && last != 0 && float32(total)-last > holdTolerance {
		return ""
	}
	return mark
}

// W14: watches not on hold whose AniList status says it's on hiatus or ended (W5
// suggests it from the checks too).
func checkHoldSuggested(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		mark := s.suggestedHold(w)
		if w.Hold != "" || mark == "" {
			continue
		}
		code, args := "health.message.status_put_on_hold", map[string]string{"hold": string(mark)}
		if last, total := s.chapterCounts(w); last != 0 {
			code, args["last"] = "health.message.status_put_on_hold_last", stringutil.FormatFloat32(last)
			if total != 0 {
				code, args["total"] = "health.message.status_put_on_hold_of", strconv.Itoa(total)
			}
		}
		out = append(out, Finding{Severity: Info, Subject: watchSubject(w),
			MessageCode: code, MessageArgs: library.StatusArgs(args, w.Status),
			Fix: Fix{
				Steps:    []Action{{Kind: ActionHold, Watch: w.ID, Mark: mark}},
				NoteCode: "health.note.checks_once_more_for",
				Action:   &Action{Kind: ActionHold, Watch: w.ID, Mark: mark},
			}})
	}
	return out
}

// W16: watches with a hold of their own other than their library manga's: joining didn't
// decide (ended may be wrong), the manga's applies meanwhile.
func checkHoldConflict(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		own := w.Watch.Hold
		if w.LibraryManga == 0 || !storage.HoldConflict(w.Hold, own) {
			continue
		}
		f := Finding{Severity: Warning, Subject: watchSubject(w),
			MessageCode: "health.message.hold_conflict", MessageArgs: map[string]string{"watch": strconv.FormatInt(w.ID, 10), "own": string(own), "library": string(w.Hold)},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionHold, Manga: w.LibraryManga, Mark: w.Hold}, {Kind: ActionHold, Manga: w.LibraryManga, Mark: own}},
				NoteCode: "health.note.hold_conflict", NoteArgs: map[string]string{"library": w.Hold, "watch": own},
				Action: &Action{Kind: ActionHold, Watch: w.ID, Mark: w.Hold},
			}}
		f.detail("health.detail.hold_applies", map[string]string{"manga": strconv.FormatInt(w.LibraryManga, 10), "hold": string(w.Hold)})
		out = append(out, f)
	}
	return out
}

// W15: watches (not on hold) whose last check found the provider missing the library's chapters, and
// (network) unwatched mangas whose provider does: they may need another provider.
func checkCoverage(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if w.Coverage == "" || w.NeedsRelink || w.Hold != "" {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: watchSubject(w),
			MessageCode: "health.message.another_provider", MessageArgs: map[string]string{"coverage": w.Coverage},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionRelink, Watch: w.ID}, {Kind: ActionHold, Watch: w.ID, Mark: watch.MarkProvider}},
				NoteCode: "health.note.relink_all_chapters",
				Action:   &Action{Kind: ActionHold, Watch: w.ID, Mark: watch.MarkProvider, Reason: w.Coverage},
			}})
	}
	for _, m := range s.mangas {
		r, ok := s.chapters[m.ID]
		if !ok || !r.forNew || r.err != nil || m.NewProvider != "" || slices.Contains(s.coverageExempt, s.providerInfo(r.provider).ID) || s.providerInfo(r.provider).Traits.PartialChapters {
			continue
		}
		have := map[float32]bool{}
		for _, n := range s.numbers[m.ID] {
			have[n] = true
		}
		coverage := watch.Coverage(slices.Concat(r.Listed, r.Unavailable), have, s.coverageMin)
		if coverage == "" {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: mangaSubject(m), Network: true,
			MessageCode: "health.message.another_provider_is", MessageArgs: map[string]string{"provider": r.provider, "coverage": strings.TrimPrefix(coverage, "the provider ")},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionMove, Manga: m.ID}, {Kind: ActionHold, Manga: m.ID, Mark: watch.MarkProvider}},
				NoteCode: "health.note.move_provider_with_all",
			}})
	}
	return out
}

// W6: watches of providers that aren't installed.
func checkProviderMissing(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if !w.ProviderMissing {
			continue
		}
		sev := Error
		if !w.Enabled {
			sev = Warning
		}
		out = append(out, Finding{Severity: sev, Subject: watchSubject(w),
			MessageCode: "health.message.provider_not_installed", MessageArgs: map[string]string{"provider": w.Provider},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionRelink, Watch: w.ID}},
				NoteCode: "health.note.install_provider_again_re",
			}})
	}
	return out
}

// W7: providers whose every enabled watch failed its last check (two or more): the
// provider or its site is broken, not the mangas. With the network checks A2's probe
// says whether it answers now.
func checkProviderFailing(s *snapshot) []Finding {
	byProvider := map[string][]watch.Watch{}
	var providers []string
	for _, w := range s.watches {
		if !w.Enabled || w.ProviderMissing || w.NeedsRelink {
			continue
		}
		p := s.providerInfo(w.Provider).ID
		if _, ok := byProvider[p]; !ok {
			providers = append(providers, p)
		}
		byProvider[p] = append(byProvider[p], w)
	}
	slices.Sort(providers)
	var out []Finding
	for _, p := range providers {
		ws := byProvider[p]
		if len(ws) < 2 || slices.ContainsFunc(ws, func(w watch.Watch) bool { return w.Failures == 0 }) {
			continue
		}
		f := Finding{Severity: Warning, Subject: Subject{Kind: "provider", Name: p},
			MessageCode: "health.message.all_watches_failed", MessageArgs: map[string]string{"n": strconv.Itoa(len(ws))}}
		if s.backoff > 0 && !slices.ContainsFunc(ws, func(w watch.Watch) bool { return w.Failures < s.backoff }) {
			f.Severity = Error
			f.MessageCode = "health.message.all_watches_failed_backoff"
		}
		for _, w := range ws {
			args := map[string]string{"watch": strconv.FormatInt(w.ID, 10), "title": w.Title, "n": strconv.Itoa(w.Failures), "error": w.LastError}
			if w.LastError != "" {
				f.detail("health.detail.watch_failed_error", args)
			} else {
				f.detail("health.detail.watch_failed", args)
			}
		}
		f.Fix.Steps = []Action{{Kind: ActionLog, Provider: p}, {Kind: ActionCheck, Provider: p}}
		if probe, ok := s.probes[p]; ok {
			switch {
			case probe.answered():
				f.detail("health.detail.answers_now", nil)
			case probe.Skipped == "":
				f.detail("health.detail.still_down", map[string]string{"error": probe.Err.Error()})
			}
		} else if !s.network {
			f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionFindings, Checks: []string{"W7", "A2"}, Network: true})
		}
		f.Fix.NoteCode = "health.note.failing_newer_mangal"
		if s.isLua(p) {
			f.Fix.NoteCode = "health.note.failing_provider_update"
			f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionUpdateProviders})
		}
		out = append(out, f)
	}
	return out
}

// W13: watches whose manga id is from the provider's old site (its downloads' chapter
// URLs): moved by a provider id migration that kept the ids, never re-linked (watches
// migrated before migrations flagged them). A check would fail with not found.
func checkOldSiteWatches(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if w.NeedsRelink {
			continue
		}
		old, ok := s.oldSite(w.Provider, w.MangaID)
		if !ok {
			continue
		}
		name := s.providerInfo(w.Provider).Name
		f := Finding{Severity: Warning, Subject: watchSubject(w),
			MessageCode: "health.message.old_site_id", MessageArgs: map[string]string{"id": w.MangaID, "site": old, "provider": name},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionRelink, Watch: w.ID, Provider: w.Provider}},
				NoteCode: "health.note.old_site_relink", NoteArgs: map[string]string{"provider": name},
			}}
		f.detail("health.detail.old_site_urls", map[string]string{"site": old})
		if !w.Enabled {
			f.Severity = Info
		}
		out = append(out, f)
	}
	return out
}

// L10: library sources whose manga id is from the provider's old site (as W13), not of
// a watch W13 reports.
func checkOldSiteSources(s *snapshot) []Finding {
	watched := map[[2]string]bool{}
	for _, w := range s.watches {
		watched[[2]string{w.Provider, w.MangaID}] = true
	}
	var out []Finding
	for _, m := range s.mangas {
		for _, src := range m.Sources {
			if watched[[2]string{src.Provider, src.MangaID}] {
				continue
			}
			old, ok := s.oldSite(src.Provider, src.MangaID)
			if !ok {
				continue
			}
			name := s.providerInfo(src.Provider).Name
			f := Finding{Severity: Info, Subject: mangaSubject(m),
				MessageCode: "health.message.old_site_provider_manga", MessageArgs: map[string]string{"source": src.Provider, "id": src.MangaID, "site": old, "provider": name},
				Fix: Fix{
					Steps:    []Action{{Kind: ActionMove, Manga: m.ID, Provider: src.Provider}},
					NoteCode: "health.note.old_site_source", NoteArgs: map[string]string{"provider": name},
				}}
			f.detail("health.detail.old_site_urls", map[string]string{"site": old})
			out = append(out, f)
		}
	}
	return out
}

// W8: watches under an old provider id.
func checkWatchOldID(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		l, alias, ok := libmangal.FindLoader(s.loaders, w.Provider)
		if !ok || alias == nil {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: watchSubject(w),
			MessageCode: "health.message.old_provider_id", MessageArgs: map[string]string{"old": w.Provider, "new": l.Info().ID},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionMigrate}, {Kind: ActionRelink, Watch: w.ID, Provider: l.Info().ID}},
				NoteCode: "health.note.moves_new_watch_needs",
			}})
	}
	return out
}

// W9: watches whose own schedule doesn't parse (watch.schedule is used instead).
func checkSchedule(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if w.Schedule == "" {
			continue
		}
		if _, err := watch.ParseSchedule(w.Schedule); err != nil {
			out = append(out, Finding{Severity: Warning, Subject: watchSubject(w),
				MessageCode: "health.message.invalid_schedule", MessageArgs: map[string]string{"schedule": w.Schedule, "error": err.Error()},
				Fix: Fix{
					Steps:    []Action{{Kind: ActionEdit, Watch: w.ID, Key: EditSchedule}},
					NoteCode: "health.note.empty_schedule_default",
				}})
		}
	}
	return out
}

// W10: library mangas no watch keeps up to date, as one summary by publication status;
// the mangas are its items (ongoing or unknown first, the ones to watch). Finished and
// cancelled ones are fine unwatched.
func checkNotWatched(s *snapshot) []Finding {
	var items []Finding
	var done, hiatus, open int
	for _, m := range s.unwatched() {
		status := library.StatusLabel(m.Status)
		f := Finding{Check: "W10", Category: Watches, Severity: Info, Subject: mangaSubject(m)}
		switch {
		case library.StatusDone(m.Status):
			done++
			f.say("health.message.not_watched_fine", library.StatusArgs(map[string]string{}, m.Status))
		case m.Status == storage.PublicationHiatus:
			hiatus++
			f.say("health.message.not_watched_hiatus", nil)
		case status == "":
			open++
			f.say("health.message.not_watched_unknown", nil)
		default:
			open++
			f.say("health.message.not_watched_status", library.StatusArgs(map[string]string{}, m.Status))
		}
		if src, ok := installedSource(s, m); ok {
			f.Fix.Steps = []Action{{Kind: ActionWatch, Manga: m.ID, Provider: src.Provider, MangaID: src.MangaID}}
			f.Fix.Action = &Action{Kind: ActionWatch, Manga: m.ID, Provider: src.Provider, MangaID: src.MangaID}
		} else {
			f.Fix.Steps = []Action{{Kind: ActionWatch, Manga: m.ID, Title: m.Title}}
			f.Fix.NoteCode = "health.note.no_provider_source_an"
			if len(m.Sources) != 0 {
				f.Fix.NoteCode = "health.note.providers_not_installed"
			}
			for _, src := range m.Sources {
				if old, ok := s.oldSite(src.Provider, src.MangaID); ok {
					f.Fix.Steps = []Action{{Kind: ActionWatch, Manga: m.ID, Provider: src.Provider, Title: m.Title}}
					f.Fix.NoteCode, f.Fix.NoteArgs = "health.note.old_site_search", map[string]string{"site": old, "provider": src.Provider}
					break
				}
			}
		}
		items = append(items, f)
	}
	if len(items) == 0 {
		return nil
	}
	rank := func(f Finding) int {
		switch {
		case f.MessageCode == "health.message.not_watched_fine":
			return 2
		case f.MessageCode == "health.message.not_watched_hiatus":
			return 1
		}
		return 0
	}
	slices.SortStableFunc(items, func(a, b Finding) int { return rank(a) - rank(b) })
	var parts []string
	// the parts are a list in one arg, each from its own message
	if open != 0 {
		parts = append(parts, i18n.N("health.message.part.ongoing", open, nil))
	}
	if hiatus != 0 {
		parts = append(parts, i18n.N("health.message.part.hiatus", hiatus, nil))
	}
	if done != 0 {
		parts = append(parts, i18n.N("health.message.part.finished", done, nil))
	}
	f := Finding{Severity: Info, Subject: Subject{Kind: "library", Name: "library"},
		MessageCode: "health.message.not_watched", MessageArgs: map[string]string{"n": strconv.Itoa(len(items)), "parts": strings.Join(parts, ", ")},
		Items: items,
		Fix: Fix{
			Steps:    []Action{{Kind: ActionFindings, Checks: []string{"W10"}}, {Kind: ActionFindings, Checks: []string{"W12"}, Network: true}},
			NoteCode: "health.note.list_watch_each_network",
		}}
	if s.network {
		f.Fix.Steps = f.Fix.Steps[:1]
		f.Fix.NoteCode = "health.note.list_watch_each_w12"
	}
	return []Finding{f}
}

// unwatched are the library mangas with chapters no watch keeps up to date.
func (s *snapshot) unwatched() []storage.Manga {
	watched := map[int64]bool{}
	for _, w := range s.watches {
		if id := s.watchedManga(w); id != 0 {
			watched[id] = true
		}
	}
	var out []storage.Manga
	for _, m := range s.mangas {
		if !watched[m.ID] && m.Chapters != 0 {
			out = append(out, m)
		}
	}
	return out
}

// installedSource is the manga's current source, else the first one, whose provider is
// installed.
func installedSource(s *snapshot, m storage.Manga) (storage.Source, bool) {
	for _, src := range m.Sources {
		if s.installed(src.Provider) && !strings.HasPrefix(src.MangaID, storage.PlaceholderPrefix) && src.MangaID != "" {
			if _, old := s.oldSite(src.Provider, src.MangaID); !old {
				return src, true
			}
		}
	}
	return storage.Source{}, false
}

// W11: library mangas watched by more than one enabled watch (two providers downloading
// into one folder).
func checkWatchedTwice(s *snapshot) []Finding {
	byManga := map[int64][]watch.Watch{}
	for _, w := range s.watches {
		if !w.Enabled {
			continue
		}
		if id := s.watchedManga(w); id != 0 {
			byManga[id] = append(byManga[id], w)
		}
	}
	var out []Finding
	for _, m := range s.mangas {
		ws := byManga[m.ID]
		if len(ws) < 2 {
			continue
		}
		// keep the watch of its current source, else the first
		keep := 0
		if len(m.Sources) != 0 {
			for i, w := range ws {
				if w.Provider == m.Sources[0].Provider && w.MangaID == m.Sources[0].MangaID {
					keep = i
				}
			}
		}
		f := Finding{Severity: Warning, Subject: mangaSubject(m), MessageCode: "health.message.watched_twice", MessageArgs: map[string]string{"n": strconv.Itoa(len(ws))},
			Fix: Fix{NoteCode: "health.note.watched_twice", NoteArgs: map[string]string{"watch": strconv.FormatInt(ws[keep].ID, 10)}}}
		for i, w := range ws {
			code := "health.detail.watch_other"
			if i == keep {
				code = "health.detail.watch_keep"
			}
			f.detail(code, map[string]string{"watch": strconv.FormatInt(w.ID, 10), "title": w.Title, "provider": w.Provider})
			if i != keep {
				f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionPause, Watch: w.ID})
			}
		}
		out = append(out, f)
	}
	return out
}

// gaps are a library manga's missing chapters (G1) and its watches.
type gaps struct {
	missing []int
	// before are the missing ones up to a watch's from: no check downloads them
	before  []int
	from    float32
	watches []watch.Watch
	// filling is true when an enabled watch fills its gaps
	filling bool
}

// gapsOf are the manga's missing chapters: whole numbers between the first and last
// downloaded ones (a .5 is never missing), not in a watch's skip list. Those up to a
// watch's from are apart (before).
func (s *snapshot) gapsOf(m storage.Manga) gaps {
	have := s.numbers[m.ID]
	if len(have) < 2 {
		return gaps{}
	}
	g := gaps{watches: s.watchesOf(m), from: -1}
	var skip []float32
	for _, w := range g.watches {
		if w.From != nil && *w.From > g.from {
			g.from = *w.From
		}
		skip = append(skip, w.Skip...)
		g.filling = g.filling || w.Gaps && w.Enabled
	}
	all := missingNumbers(have, -1, skip)
	i := 0
	for i < len(all) && float32(all[i]) <= g.from {
		i++
	}
	g.before, g.missing = all[:i], all[i:]
	return g
}

// G1: chapter numbers missing (gapsOf).
func checkGaps(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		g := s.gapsOf(m)
		missing, ws := g.missing, g.watches
		if len(g.before) != 0 {
			// its own Part: a dismissal of the other gaps doesn't hide these, nor theirs those
			out = append(out, Finding{Severity: Info, Subject: mangaSubject(m), Part: "before",
				MessageCode: "health.message.missing_before_watch",
				MessageArgs: map[string]string{"n": strconv.Itoa(len(g.before)), "chapters": formatRanges(g.before)},
				Fix:         Fix{NoteCode: "health.note.before_watch_start", NoteArgs: map[string]string{"from": stringutil.FormatFloat32(g.from)}}})
		}
		if len(missing) == 0 {
			continue
		}
		f := Finding{Severity: Warning, Subject: mangaSubject(m),
			MessageCode: "health.message.chapters_missing", MessageArgs: map[string]string{"n": strconv.Itoa(len(missing)), "chapters": formatRanges(missing)}}
		if len(ws) == 0 {
			f.Fix.NoteCode = "health.note.not_watched"
			if src, ok := installedSource(s, m); ok {
				f.Fix.Steps = []Action{{Kind: ActionWatch, Manga: m.ID, Provider: src.Provider, MangaID: src.MangaID, Gaps: true}}
			}
		} else {
			w := ws[0]
			for _, x := range ws {
				if x.Enabled {
					w = x
					break
				}
			}
			if g.filling {
				f.Severity = Info
				f.MessageCode = "health.message.chapters_missing_filling"
			}
			f.Fix.Steps = []Action{{Kind: ActionCheck, Watch: w.ID, Gaps: true}}
			f.Fix.NoteCode = "health.note.downloads"
			if len(missing) <= 20 {
				f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionEdit, Watch: w.ID, Key: EditSkip, Value: joinInts(missing, ",")})
				f.Fix.NoteCode = "health.note.downloads_skip"
			}
		}
		if s.network && s.running["G2"] {
			if r, ok := s.chapters[m.ID]; ok && r.err == nil && len(ws) != 0 {
				// G2 knows which ones the provider has: its fix, not a check that may find none
				f.Fix.Steps = nil
				f.Fix.NoteCode = "health.note.g2_has_fix_which"
			} else {
				f.Fix.NoteCode = map[string]string{
					"health.note.not_watched":    "health.note.not_watched_g2",
					"health.note.downloads":      "health.note.downloads_g2",
					"health.note.downloads_skip": "health.note.downloads_skip_g2",
				}[f.Fix.NoteCode]
			}
		}
		out = append(out, f)
	}
	return out
}

// maxGapSpan is the most numbers between two chapters that count as missing: more is a
// numbering outlier (a date as the chapter number), not a gap.
const maxGapSpan = 1000

// missingNumbers are the whole numbers strictly between the first and last of have
// (sorted) that it doesn't have, above from and not in skip; not between two chapters
// more than maxGapSpan apart.
func missingNumbers(have []float32, from float32, skip []float32) []int {
	var missing []int
	for i := 1; i < len(have); i++ {
		lo, hi := float64(have[i-1]), float64(have[i])
		if math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsInf(hi, 0) || hi-lo > maxGapSpan {
			continue
		}
		for n := int(math.Floor(lo)) + 1; float64(n) < hi; n++ {
			f := float32(n)
			if f <= from || slices.Contains(skip, f) {
				continue
			}
			missing = append(missing, n)
		}
	}
	return missing
}

// formatRanges is "2-5, 8, 10-12".
func formatRanges(ns []int) string {
	var parts []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		if j == i {
			parts = append(parts, strconv.Itoa(ns[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", ns[i], ns[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

func joinInts(ns []int, sep string) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, sep)
}

// G3: chapters the last check failed to download, retried by the next one.
func checkRetry(s *snapshot) []Finding {
	var out []Finding
	for _, w := range s.watches {
		if len(w.Retry) == 0 {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: watchSubject(w),
			MessageCode: "health.message.retry", MessageArgs: map[string]string{"n": strconv.Itoa(len(w.Retry)), "chapters": watch.FormatNumbers(w.Retry)},
			Fix: Fix{Steps: []Action{{Kind: ActionCheck, Watch: w.ID}}}})
	}
	return out
}

var linkNames = map[metadata.IDCode]string{
	metadata.IDCodeAnilist:      "AniList",
	metadata.IDCodeKitsu:        "Kitsu",
	metadata.IDCodeMyAnimeList:  "MyAnimeList",
	metadata.IDCodeMangaUpdates: "MangaUpdates",
}

// anilistSuggestion is the AniList id to link the manga to (the folder tag's, else a
// watch's binding) and where it's from (a detail); linked is true when it has an AniList link.
func (s *snapshot) anilistSuggestion(m storage.Manga) (linked bool, suggest string, from i18n.Msg) {
	info := library.LinkInfoOf(m, s.sourceBindings(m), nil)
	al := info.Source(metadata.IDCodeAnilist)
	if al.Linked() {
		return true, "", i18n.Msg{}
	}
	if suggest := al.Suggested(); suggest != "" {
		return false, suggest, i18n.Msg{Code: "health.detail.folder_says_anilist", Args: map[string]string{"anilist": suggest}}
	}
	for _, w := range s.watchesOf(m) {
		if w.AnilistID != 0 {
			id := strconv.Itoa(w.AnilistID)
			return false, id, i18n.Msg{Code: "health.detail.watch_bound_anilist", Args: map[string]string{"watch": strconv.FormatInt(w.ID, 10), "anilist": id}}
		}
	}
	return false, "", i18n.Msg{}
}

// M1: library mangas without an AniList link, with the id the folder or a watch has; with
// the network checks AniList's closest match to its title for the others.
func checkNoAnilist(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		linked, suggest, from := s.anilistSuggestion(m)
		if linked {
			continue
		}
		info := library.LinkInfoOf(m, s.sourceBindings(m), nil)
		f := Finding{Severity: Warning, Subject: mangaSubject(m), MessageCode: "health.message.no_anilist"}
		search := Action{Kind: ActionLink, Manga: m.ID, Source: metadata.IDCodeAnilist}
		var others []string
		for _, code := range []metadata.IDCode{metadata.IDCodeKitsu, metadata.IDCodeMyAnimeList, metadata.IDCodeMangaUpdates} {
			if src := info.Source(code); src.Linked() {
				others = append(others, linkNames[code]+" "+src.Current())
			}
		}
		if len(others) != 0 {
			f.Severity = Info
			f.say("health.message.no_anilist_others", map[string]string{"others": strings.Join(others, ", ")})
		}
		match, searched := s.anilist[m.ID]
		switch {
		case suggest != "":
			f.detailMsg(from)
		case s.fromMAL[m.ID] != "":
			suggest = s.fromMAL[m.ID]
			f.Network = true
			f.detail("health.detail.anilist_has_mal", map[string]string{"anilist": suggest, "mal": info.Source(metadata.IDCodeMyAnimeList).Current()})
		case searched && !match.Bad():
			suggest = match.Metadata.ID().Raw
			f.Network = true
			f.detail("health.detail.anilist_found", map[string]string{"anilist": suggest, "title": match.Metadata.Title(), "score": fmt.Sprintf("%.2f", match.Score)})
		case searched:
			f.Network = true
			f.detail("health.detail.anilist_closest", map[string]string{"anilist": match.Metadata.ID().Raw, "title": match.Metadata.Title(), "score": fmt.Sprintf("%.2f", match.Score)})
			f.Fix.Steps = []Action{{Kind: ActionLink, Manga: m.ID, Source: metadata.IDCodeAnilist, IDs: []string{match.Metadata.ID().Raw}}, search}
			f.Fix.NoteCode = "health.note.check_anilist_first_search"
			out = append(out, f)
			continue
		}
		if suggest != "" {
			f.Fix.Action = &Action{Kind: ActionLink, Manga: m.ID, Source: metadata.IDCodeAnilist, IDs: []string{suggest}}
			f.Fix.Steps = []Action{*f.Fix.Action, search}
		} else {
			f.Fix.Steps = []Action{{Kind: ActionCheckIDs}, search}
			f.Fix.NoteCode = "health.note.check_suggests_anilist_ids"
			if s.network {
				f.Fix.Steps = f.Fix.Steps[1:]
				f.Fix.NoteCode = "health.note.anilist_search_found_nothing"
			}
		}
		out = append(out, f)
	}
	return out
}

// M3: library mangas whose links disagree: their own ids, their sources' bindings, the
// folder tag (library.LinkSource.Disagreements, the .libmangal.json only in the fs tier);
// and the links to pick the backups saved (a MangaDex Kitsu link against Kitsu's mapping).
func checkDisagreements(s *snapshot) []Finding {
	var out []Finding
	byID := map[int64]storage.Manga{}
	for _, m := range s.mangas {
		byID[m.ID] = m
	}
	for _, p := range s.picks {
		m, ok := byID[p.Manga]
		switch {
		case !ok:
			continue
		case p.Source == storage.PickSource:
			// linking a source settles it
			if len(m.Sources) == 0 {
				out = append(out, sourcePick(m, p))
			}
			continue
		}
		name := linkNames[p.Source]
		var froms []string
		f := Finding{Severity: Warning, Subject: mangaSubject(m), Part: "pick-" + string(p.Source)}
		for _, c := range p.Candidates {
			froms = append(froms, fmt.Sprintf("%s (%s)", c.ID, c.FromName()))
			f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionLink, Manga: m.ID, Source: p.Source, IDs: []string{c.ID}})
		}
		f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionDismissPick, Manga: m.ID, Source: p.Source})
		f.say("health.message.pick_between", map[string]string{"site": name, "ids": strings.Join(froms, " and ")})
		f.detail("health.detail.pick_found", map[string]string{"date": p.Found.Format(time.DateOnly), "anilist": p.AniList})
		f.Fix.NoteCode = "health.note.linking_either_settles_dismiss"
		f.Fix.Action = &Action{Kind: ActionPick, Manga: m.ID, Source: p.Source, IDs: p.IDs()}
		out = append(out, f)
	}
	for _, m := range s.mangas {
		var marker *libmangal.MangaDirInfo
		if s.fs != nil {
			marker = s.fs.markers[m.ID]
		}
		info := library.LinkInfoOf(m, s.sourceBindings(m), marker)
		for _, src := range info.Sources {
			dis := src.Disagreements()
			if len(dis) == 0 {
				continue
			}
			cur, name := src.Current(), linkNames[src.Code]
			f := Finding{Severity: Warning, Subject: mangaSubject(m), Part: string(src.Code),
				MessageCode: "health.message.ids_disagree", MessageArgs: map[string]string{"site": name, "id": cur, "where": src.Where()}}
			link := func(id string) Action {
				return Action{Kind: ActionLink, Manga: m.ID, Source: src.Code, IDs: []string{id}}
			}
			tagOnly := len(dis) == 1 && src.Tag != "" && src.Tag != cur
			f.Fix.Action = &Action{Kind: ActionLink, Manga: m.ID, Source: src.Code, IDs: []string{cur}}
			f.Fix.NoteArgs = map[string]string{"tag": src.Tag, "current": cur}
			switch {
			case tagOnly && src.Code == metadata.IDCodeAnilist:
				f.Fix.Action.IDs = append(f.Fix.Action.IDs, src.Tag)
				f.Fix.Steps = []Action{{Kind: ActionRename, Manga: m.ID}, link(src.Tag)}
				f.Fix.NoteCode = "health.note.tag_anilist"
			case tagOnly:
				f.Fix.Action.IDs = []string{src.Tag, cur}
				f.Fix.Steps = []Action{link(src.Tag)}
				f.Fix.NoteCode = "health.note.tag_link"
			default:
				f.Fix.Steps = []Action{link(cur)}
				rename := src.Code == metadata.IDCodeAnilist && src.Tag != "" && src.Tag != cur
				if rename {
					// the folder tag only changes with the folder's name
					f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionRename, Manga: m.ID})
				}
				sug := src.Suggested()
				folder := sug != "" && sug != cur
				if folder {
					f.Fix.Action.IDs = append(f.Fix.Action.IDs, sug)
					f.Fix.Steps = append(f.Fix.Steps, link(sug))
					f.Fix.NoteArgs["suggested"] = sug
				}
				switch {
				case rename && folder:
					f.Fix.NoteCode = "health.note.links_keep_rename_folder"
				case rename:
					f.Fix.NoteCode = "health.note.links_keep_rename"
				case folder:
					f.Fix.NoteCode = "health.note.links_keep_folder"
				default:
					f.Fix.NoteCode = "health.note.links_keep"
				}
			}
			out = append(out, f)
		}
	}
	return append(out, markerFindings(s)...)
}

// M6: library mangas sharing a metadata id (library.Duplicates), with the suggested keep.
func checkDuplicates(s *snapshot) []Finding {
	watched := func(m storage.Manga) bool { return len(s.watchesOf(m)) != 0 }
	var out []Finding
	for _, d := range library.Duplicates(s.mangas, s.allBindings, watched) {
		keep := d.Keep()
		action := &Action{Kind: ActionMerge}
		for _, dm := range d.Mangas {
			action.Mangas = append(action.Mangas, dm.Manga.ID)
		}
		f := Finding{Severity: Warning, Subject: mangaSubject(keep),
			MessageCode: "health.message.duplicate", MessageArgs: map[string]string{"site": d.Source(), "id": d.Raw, "n": strconv.Itoa(len(d.Mangas)), "keep": strconv.FormatInt(keep.ID, 10)},
			Fix: Fix{
				NoteCode: "health.note.keep_is_watched_then",
				Action:   action,
			}}
		for i, dm := range d.Mangas {
			code := "health.detail.duplicate_other"
			if i == 0 {
				code = "health.detail.duplicate_keep"
			}
			line := dm.Text(s.root)
			args := maps.Clone(line.Args)
			args["line_code"] = line.Code
			f.detail(code, args)
			if i != 0 {
				f.Fix.Steps = append(f.Fix.Steps, Action{Kind: ActionMerge, Mangas: []int64{keep.ID, dm.Manga.ID}})
			}
		}
		out = append(out, f)
	}
	return out
}

// L3: data under old provider ids.
func checkOldIDs(s *snapshot) []Finding {
	var out []Finding
	for _, id := range s.oldIDs {
		f := Finding{Severity: Warning, Subject: Subject{Kind: "provider", Name: id.Old},
			MessageCode: "health.message.old_provider_data", MessageArgs: map[string]string{"old": id.Old, "new": id.New, "name": id.Name},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionMigrate}},
				NoteCode: "health.note.moves_new_moved_watches",
			}}
		f.detail("health.detail.old_provider_counts", map[string]string{"mangas": strconv.Itoa(id.Sources), "downloads": strconv.Itoa(id.Downloads), "reads": strconv.Itoa(id.Reads),
			"watches": strconv.Itoa(id.Watches), "bindings": strconv.Itoa(id.Bindings), "tracking": strconv.Itoa(id.Tracking), "cache": strconv.Itoa(id.Cache)})
		out = append(out, f)
	}
	return out
}

// L12: what the library's chapters lack of what mangal records of a chapter now (library
// upgrade), one summary: a chapter without a provider manga though its manga has a source
// is a warning (nothing should leave one), the rest info. Its items are the chapters
// without a source id per manga and provider, each fixed by setting their site manga
// (library origin); a provider that isn't installed never can, its chapters aren't listed.
func checkChapterRecords(s *snapshot) []Finding {
	plan := s.upgrade
	f := Finding{Severity: Info, Subject: Subject{Kind: "library", Name: "library"},
		Fix: Fix{Steps: []Action{{Kind: ActionUpgrade}}, NoteCode: "health.note.plans_kind_per_manga"}}
	var parts []string
	for _, k := range plan.Kinds {
		if k.Kind == library.UpgradeOrigin {
			f.Severity = Warning
		}
		parts = append(parts, fmt.Sprintf("%s: %s", k.What, stringutil.Quantify(k.Chapters, "chapter", "chapters")))
		f.detail("health.detail.upgrade_kind", map[string]string{"what": k.What, "n": strconv.Itoa(k.Chapters), "mangas": i18n.N("health.detail.part.mangas", k.Mangas, nil)})
	}
	noID, gone := 0, 0
	for _, m := range plan.Mangas {
		for _, p := range m.NoSourceID {
			if !s.installed(p.Provider) {
				continue
			}
			if p.Gone {
				// no id can fix them: the manga moves to a provider that has it
				gone += p.Chapters
				f.Items = append(f.Items, Finding{Severity: Warning, Subject: Subject{Kind: "manga", ID: m.ID, Name: m.Title}, Part: p.Provider,
					MessageCode: "health.message.chapters_gone", MessageArgs: library.ChaptersArgs(map[string]string{"provider": p.Provider}, p.Ranges),
					Fix: Fix{
						Steps:    []Action{{Kind: ActionMove, Manga: m.ID}},
						NoteCode: "health.note.move_manga_provider_that",
					}})
				continue
			}
			noID += p.Chapters
			f.Items = append(f.Items, Finding{Severity: Info, Subject: Subject{Kind: "manga", ID: m.ID, Name: m.Title}, Part: p.Provider,
				MessageCode: "health.message.chapters_no_id", MessageArgs: library.ChaptersArgs(map[string]string{"provider": p.Provider}, p.Ranges),
				Fix: Fix{
					Steps:    []Action{{Kind: ActionOrigin, Manga: m.ID, Provider: p.Provider}, {Kind: ActionLookUpIDs, Manga: m.ID, Provider: p.Provider}},
					NoteCode: "health.note.set_their_manga_site",
				}})
		}
	}
	if noID != 0 {
		parts = append(parts, i18n.N("health.message.part.no_id", noID, nil))
		f.detail("health.detail.upgrade_no_id", map[string]string{"n": strconv.Itoa(noID)})
	}
	if gone != 0 {
		f.Severity = Warning
		parts = append(parts, i18n.N("health.message.part.gone", gone, nil))
		f.detail("health.detail.upgrade_gone", map[string]string{"n": strconv.Itoa(gone)})
	}
	if len(parts) == 0 {
		return nil
	}
	f.say("health.message.fill_in", map[string]string{"parts": strings.Join(parts, "; ")})
	return []Finding{f}
}

// L13: history (reads, reader positions, tracking) of a provider manga the library has
// under another provider id: it's the library manga's once the old id is migrated.
func checkUnattached(s *snapshot) []Finding {
	var out []Finding
	for _, u := range s.unattached {
		key, err := s.resolve(s.providerInfo(u.Provider), u.MangaID)
		if err != nil || key.Manga == 0 {
			continue
		}
		title := i18n.T("health.message.library_manga", map[string]string{"manga": strconv.FormatInt(key.Manga, 10)})
		if i := slices.IndexFunc(s.mangas, func(m storage.Manga) bool { return m.ID == key.Manga }); i >= 0 {
			title = s.mangas[i].Title
		}
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "provider manga", Name: u.Provider + " " + u.MangaID},
			MessageCode: "health.message.history_old_id", MessageArgs: map[string]string{"n": strconv.Itoa(u.Rows), "provider": u.Provider, "id": u.MangaID, "title": title},
			Fix: Fix{Steps: []Action{{Kind: ActionMigrate}}, NoteCode: "health.note.moves_old_provider_ids"}})
	}
	return out
}

// L7: library mangas whose sources' providers are all uninstalled.
func checkUninstalled(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		if len(m.Sources) == 0 {
			continue
		}
		var providers []string
		installed := false
		for _, src := range m.Sources {
			installed = installed || s.installed(src.Provider)
			if !slices.Contains(providers, src.Provider) {
				providers = append(providers, src.Provider)
			}
		}
		if installed {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: mangaSubject(m),
			MessageCode: "health.message.no_provider_installed", MessageArgs: map[string]string{"providers": strings.Join(providers, ", ")},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionMove, Manga: m.ID}},
				NoteCode: "health.note.install_again_move_another",
			}})
	}
	return out
}

// A3: keys of the config file mangal doesn't know (removed ones, typos) or no longer uses.
func checkConfig(s *snapshot) []Finding {
	var out []Finding
	fix := Fix{
		Steps:    []Action{{Kind: ActionConfigClean}},
		NoteCode: "health.note.drops_stale_keys_copy",
	}
	for _, k := range s.config {
		f := Finding{Severity: Warning, Subject: Subject{Kind: "config", Name: "config"}, Part: k.Key, Fix: fix}
		switch {
		case k.Retired:
			f.Severity = Info
			f.say("health.message.config_unused", map[string]string{"key": k.Key, "reason": k.Reason})
		case k.Suggestion != "":
			f.say("health.message.config_typo", map[string]string{"key": k.Key, "suggestion": k.Suggestion})
			f.Fix.Steps = append(slices.Clip(f.Fix.Steps), Action{Kind: ActionConfigSet, Key: k.Suggestion})
			f.Fix.NoteCode = "health.note.drop_set_key_was"
		default:
			f.say("health.message.config_unknown", map[string]string{"key": k.Key})
		}
		out = append(out, f)
	}
	return out
}

// A1: logins that expired, Lua providers that didn't load, notifications without a
// webhook, the storage's notices.
func checkAccounts(s *snapshot) []Finding {
	var out []Finding
	a := s.accounts
	for _, l := range a.Logins {
		sev := Warning
		if !l.Needed {
			sev = Info
		}
		out = append(out, Finding{Severity: sev, Subject: Subject{Kind: "account", Name: l.Service}, Message: l.Message,
			Fix: Fix{Steps: []Action{{Kind: ActionLogin, Source: l.Source}}}})
	}
	for _, err := range a.Skipped {
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "account", Name: "Lua providers"}, Part: err.Error(),
			MessageCode: "health.message.skipped", MessageArgs: map[string]string{"error": err.Error()},
			Fix: Fix{Steps: []Action{{Kind: ActionUpdateProviders}}, NoteCode: "health.note.update_providers_remove_broken"}})
	}
	if a.Notify != "" && a.Notify != watch.NotifyNone && !a.Webhook && (!s.watchesLoaded || len(s.watches) != 0) {
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "account", Name: "Discord"},
			MessageCode: "health.message.no_webhook", MessageArgs: map[string]string{"notify": a.Notify},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionWebhook}, {Kind: ActionConfigSet, Key: "watch.notify", Value: watch.NotifyNone}},
				NoteCode: "health.note.set_webhook_turn_notifications",
			}})
	}
	for _, n := range a.Notices {
		out = append(out, Finding{Severity: Info, Subject: Subject{Kind: "account", Name: "storage"}, Part: n, Message: n})
	}
	return out
}

// holdArgs sets args' hold to library.HoldLabel, with its code nested (hold_code).
func holdArgs(args map[string]string, hold string) map[string]string {
	args["hold"] = library.HoldLabel(hold)
	if code := library.HoldCode(hold); code != "" {
		args["hold_code"] = code
	}
	return args
}

// nestedArg are the args of a message whose arg name is m: m's own args, name its English
// and name_code its code (i18n.Nested renders it from the dictionary).
func nestedArg(name string, m i18n.Msg) map[string]string {
	args := make(map[string]string, len(m.Args)+2)
	for k, v := range m.Args {
		args[k] = v
	}
	args[name], args[name+i18n.CodeSuffix] = m.String(), m.Code
	return args
}

// relinkArgs are the args of a message with a watch's re-link reason ({reason}), its code
// nested when it has one.
func relinkArgs(reason string) map[string]string {
	if reason == "" {
		return nestedArg("reason", i18n.Msg{Code: "health.message.manga_id_may_be_wrong"})
	}
	if m := watch.RelinkReasonMsg(reason); m.Code != "" {
		return nestedArg("reason", m)
	}
	return map[string]string{"reason": reason}
}

// issueArgs are the args of a message with the watch's library issue ({issue}), its code
// nested.
func issueArgs(w watch.Watch) map[string]string {
	if w.LibraryIssueCode == "" {
		return map[string]string{"issue": w.LibraryIssue}
	}
	return nestedArg("issue", i18n.Msg{Code: w.LibraryIssueCode, Args: w.LibraryIssueArgs})
}
