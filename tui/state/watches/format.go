package watches

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/util"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

var (
	relinkStyle  = lipgloss.NewStyle().Foreground(color.Warning)
	libraryStyle = lipgloss.NewStyle().Foreground(color.Anilist)
	pausedStyle  = lipgloss.NewStyle().Foreground(color.Viewport)
)

// missingManga is a watch whose manga can't be checked as it is: it needs a re-link (a
// placeholder id too) or its provider is missing.
func missingManga(w watch.Watch) bool {
	return w.NeedsRelink || w.ProviderMissing || strings.HasPrefix(w.MangaID, storage.PlaceholderPrefix)
}

// short is a duration as 45s, 12m, 3h, 2d.
func short(d time.Duration) string { return display.ShortDuration(d) }

// ago is t relative to now, in the past.
func ago(t, now time.Time) string {
	if t.IsZero() {
		return i18n.T("tui.watches.never", nil)
	}
	return util.Ago(t, now)
}

// nextCheck is when the watch is checked next (display.NextLabel).
func nextCheck(w watch.Watch, backoff int, now time.Time) string {
	return display.NextLabel(w, display.Time(now), backoff)
}

// result is what a check found: new N, nothing, error.
func result(r storage.WatchRun) string {
	switch r.Status {
	case storage.StatusNew:
		args := map[string]string{"n": strconv.Itoa(r.New())}
		if r.Error != "" {
			return i18n.T("tui.watches.result_new_failed", args)
		}
		return i18n.T("tui.watches.result_new", args)
	case storage.StatusNone:
		return i18n.T("tui.watches.result_nothing", nil)
	case storage.StatusError:
		return i18n.T("tui.watches.result_error", nil)
	case storage.StatusSkipped:
		return i18n.T("tui.watches.result_skipped", nil)
	}
	return r.Status
}

// runReport is a watch run in full, for the viewport.
func runReport(r storage.WatchRun) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s)\n", r.Title, r.Provider)
	b.WriteString(i18n.T("tui.watches.report_started", map[string]string{"value": display.FormatTime(r.Started)}) + "\n")
	if !r.Finished.IsZero() {
		b.WriteString(i18n.T("tui.watches.report_took", map[string]string{"value": r.Finished.Sub(r.Started).Round(time.Second).String()}) + "\n")
	}
	b.WriteString(i18n.T("tui.watches.report_status", map[string]string{"value": result(r)}) + "\n")
	b.WriteString(i18n.T("tui.watches.report_from", map[string]string{"value": watch.FormatNumber(r.From)}) + "\n")
	if r.Error != "" {
		b.WriteString(i18n.T("tui.watches.report_error", map[string]string{"value": r.Error}) + "\n")
	}
	if len(r.Skipped) > 0 {
		b.WriteString(i18n.T("tui.watches.report_skipped", map[string]string{"value": watch.FormatNumbers(r.Skipped)}) + "\n")
	}
	switch n := r.New(); {
	case n > len(r.Chapters):
		// e.g. imported history that only had a count
		b.WriteString("\n" + i18n.N("tui.watches.report_new_recorded", n, map[string]string{"recorded": strconv.Itoa(len(r.Chapters))}) + "\n")
	case len(r.Chapters) != 0:
		b.WriteString("\n" + i18n.N("tui.watches.report_chapters", len(r.Chapters), nil) + "\n")
	}
	for _, ch := range r.Chapters {
		line := "  " + stringutil.FormatFloat32(ch.Number)
		if ch.Title != "" {
			line += " - " + ch.Title
		}
		if ch.Path != "" {
			line += "\n      " + ch.Path
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// schedule is the watch's schedule, or the default's.
func schedule(w watch.Watch) string {
	if w.Schedule == "" {
		return i18n.T("tui.watches.schedule_default", map[string]string{"schedule": config.Watch.Schedule.Get()})
	}
	return w.Schedule
}

func onOff(b bool) string {
	if b {
		return i18n.T("tui.watches.on", nil)
	}
	return i18n.T("tui.watches.off", nil)
}

// settings are the watch's settings and state, for its details.
func settings(w watch.Watch, backoff int, now time.Time) string {
	first := i18n.T("tui.watches.settings_first", map[string]string{"provider": w.Provider, "state": enabled(w), "id": w.MangaID})
	if status := library.StatusLabel(w.Status); status != "" {
		first += " · " + status
	}
	lines := []string{
		first,
		i18n.T("tui.watches.settings_schedule", map[string]string{"schedule": schedule(w), "gaps": onOff(w.Gaps), "metadata": bindings(w), "from": watch.FormatNumber(w.From)}),
		i18n.T("tui.watches.settings_last", map[string]string{"downloaded": watch.FormatNumber(w.LastDownloaded), "checked": ago(w.LastChecked, now), "next": nextCheck(w, backoff, now)}),
	}
	if len(w.Skip) > 0 {
		lines = append(lines, i18n.T("tui.watches.settings_skip", map[string]string{"value": watch.FormatNumbers(w.Skip)}))
	}
	if w.NeedsRelink {
		lines = append(lines, relinkStyle.Render(i18n.T("tui.watches.settings_relink", map[string]string{"label": w.RelinkLabel(), "reason": w.RelinkReason, "key": base.KeyRelink.Help().Key})))
	}
	if w.Hold != "" {
		lines = append(lines, pausedStyle.Render(i18n.T("tui.watches.settings_hold", map[string]string{"hold": markLabel(w.Hold), "key": base.KeyHold.Help().Key, "gaps": base.KeyFillGaps.Help().Key})))
	}
	if w.Coverage != "" && !w.NeedsRelink {
		lines = append(lines, relinkStyle.Render(i18n.T("tui.watches.settings_coverage", map[string]string{"coverage": w.Coverage, "relink": base.KeyRelink.Help().Key, "hold": base.KeyHold.Help().Key})))
	}
	if p := w.LibraryProblem(); p != "" {
		lines = append(lines, libraryStyle.Render(i18n.T("tui.watches.not_in_library", map[string]string{"problem": p})))
	}
	if w.LastError != "" {
		lines = append(lines, i18n.N("tui.watches.settings_failures", w.Failures, map[string]string{"error": w.LastError}))
	}
	return strings.Join(lines, "\n")
}

func enabled(w watch.Watch) string {
	switch {
	case w.Hold != "":
		return markLabel(w.Hold)
	case w.Enabled:
		return i18n.T("tui.watches.enabled", nil)
	}
	return i18n.T("tui.watches.paused_state", nil)
}

// bindings are the watch's metadata bindings as "al 132029 (default), mal 30230".
func bindings(w watch.Watch) string {
	if len(w.Bindings) == 0 {
		return i18n.T("tui.watches.none", nil)
	}
	list := make([]string, len(w.Bindings))
	for i, b := range w.Bindings {
		list[i] = fmt.Sprintf("%s %s", b.Source, b.ID)
		if b.Default && len(w.Bindings) > 1 {
			list[i] += " " + i18n.T("tui.watches.default_binding", nil)
		}
	}
	return strings.Join(list, ", ")
}
