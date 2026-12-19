package watches

import (
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/style"
)

type item struct {
	s *listState
	w watch.Watch
	// last is its latest check, nil if none in the recent runs
	last    *storage.WatchRun
	backoff int
	now     time.Time
}

func (i *item) FilterValue() string { return i.w.Title + " " + i.w.Provider }
func (i *item) ItemKey() string     { return strconv.FormatInt(i.w.ID, 10) }

func (i *item) Title() string {
	// with a filter on, the list highlights the matches by rune position in the title: it
	// has to be plain and start with the watch's title
	plain := i.s != nil && i.s.List != nil && !i.s.List.Unfiltered()
	render := func(st lipgloss.Style, s string) string {
		if plain {
			return s
		}
		return st.Render(s)
	}
	title := i.w.Title
	switch {
	case i.w.Hold != "":
		title += " " + render(pausedStyle, i18n.T("tui.watches.title_hold", map[string]string{"hold": i.w.Hold}))
	case !i.w.Enabled:
		title += " " + render(pausedStyle, i18n.T("tui.watches.title_paused", nil))
	}
	switch {
	case i.w.NeedsRelink:
		title += " " + render(relinkStyle, "("+i.w.RelinkLabel()+")")
	case i.w.Coverage != "":
		title += " " + render(relinkStyle, i18n.T("tui.watches.title_coverage", nil))
	}
	if i.w.LibraryProblem() != "" {
		title += " " + render(libraryStyle, i18n.T("tui.watches.title_not_in_library", nil))
	}
	if _, ok := i.checking(); ok {
		frame := spinnerFrames[i.s.frame%len(spinnerFrames)]
		if plain {
			title += " " + frame
		} else {
			title = style.Normal.Accent.Render(frame) + " " + title
		}
	}
	return title
}

// checking is what the watch's check does now, false when it isn't being checked.
func (i *item) checking() (liveWatch, bool) {
	if i.s == nil {
		return liveWatch{}, false
	}
	return i.s.liveOf(i.w)
}

func (i *item) Description() string {
	w := i.w
	if lw, ok := i.checking(); ok {
		state := i18n.T("tui.watches.checking", nil)
		if lw.state != "" && lw.state != "checking" {
			state = i18n.T("tui.watches.checking_state", map[string]string{"state": lw.state})
		}
		if !lw.since.IsZero() {
			state += " (" + short(max(0, i.now.Sub(lw.since))) + ")"
		}
		return w.Provider + " · " + i18n.T("tui.watches.last", map[string]string{"chapter": watch.FormatNumber(w.LastDownloaded)}) + " · " + state
	}
	if w.NeedsRelink {
		return w.Provider + " · " + w.MangaID + " · " + i18n.T("tui.watches.last", map[string]string{"chapter": watch.FormatNumber(w.LastDownloaded)}) + " · " + w.RelinkLabel() + ": " + w.RelinkReason
	}
	parts := []string{w.Provider}
	if status := library.StatusLabel(w.Status); status != "" {
		parts = append(parts, status)
	}
	parts = append(parts,
		i18n.T("tui.watches.last", map[string]string{"chapter": watch.FormatNumber(w.LastDownloaded)}),
		i18n.T("tui.watches.checked_ago", map[string]string{"ago": ago(w.LastChecked, i.now)}),
		i18n.T("tui.watches.next", map[string]string{"next": nextCheck(w, i.backoff, i.now)}),
	)
	switch {
	case i.last != nil:
		parts = append(parts, result(*i.last))
	case w.LastError != "":
		parts = append(parts, i18n.T("tui.watches.result_error", nil))
	}
	if w.Failures > 0 {
		parts = append(parts, i18n.N("tui.watches.n_failures", w.Failures, nil))
	}
	return strings.Join(parts, " · ")
}
