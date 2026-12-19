package watches

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/model/confirm"
)

// HoldTarget is what the hold key marks: a watch or a library manga, with its marks now
// and the mark suggested for it.
type HoldTarget struct {
	Watch, Manga int64
	Title        string
	// Hold is its hold mark, Provider true when it needs another provider.
	Hold     string
	Provider bool
	// Suggested is the mark suggested (watch.SuggestedHold, or MarkProvider for a
	// coverage), Why why, Reason the provider mark's reason.
	Suggested, Why, Reason string
}

// WatchHoldTarget is the hold target of a watch: AniList's status suggests a hold, its
// last check's coverage another provider.
func WatchHoldTarget(w watch.Watch) HoldTarget {
	t := HoldTarget{Watch: w.ID, Title: w.Title, Hold: w.Hold, Provider: w.NeedsRelink && w.RelinkKind == storage.RelinkProvider}
	switch {
	case w.Coverage != "" && !t.Provider:
		t.Suggested, t.Why, t.Reason = watch.MarkProvider, w.Coverage, w.Coverage
	case w.Hold == "":
		if t.Suggested = watch.SuggestedHold(w.Status); t.Suggested != "" {
			t.Why = i18n.T("library.hold.status_on_anilist", map[string]string{"status": library.StatusLabel(w.Status)})
		}
	}
	return t
}

// MangaHoldTarget is the hold target of a library manga, AniList's status suggests a hold.
func MangaHoldTarget(m storage.Manga) HoldTarget {
	t := HoldTarget{Manga: m.ID, Title: m.Title, Hold: m.Hold, Provider: m.NewProvider != ""}
	if m.Hold == "" {
		if t.Suggested = watch.SuggestedHold(m.Status); t.Suggested != "" {
			t.Why = i18n.T("library.hold.status_on_anilist", map[string]string{"status": library.StatusLabel(m.Status)})
		}
	}
	return t
}

// markLabel is the mark for people.
func markLabel(mark string) string {
	if mark == "" {
		return i18n.T("tui.watches.clear_marks", nil)
	}
	return display.HoldLabel(mark)
}

// AskHold asks which mark to set (enter: the suggested one), pick makes the change of
// the options picked.
func AskHold(d *confirm.Dialog, behind string, t HoldTarget, pick func(watch.HoldOptions) tea.Cmd) {
	opts := func(mark string) watch.HoldOptions {
		o := watch.HoldOptions{Watch: t.Watch, Manga: t.Manga, Mark: mark}
		if mark == watch.MarkProvider {
			o.Reason = t.Reason
		}
		return o
	}
	var choices []confirm.Choice
	if t.Suggested != "" {
		choices = append(choices, confirm.Choice{Key: "enter", Label: i18n.T("tui.watches.suggested", map[string]string{"mark": markLabel(t.Suggested)}), Cmd: pick(opts(t.Suggested))})
	}
	choices = append(choices,
		confirm.Choice{Key: "h", Label: i18n.T("tui.watches.choice_hiatus", nil), Cmd: pick(opts(storage.HoldHiatus))},
		confirm.Choice{Key: "e", Label: i18n.T("tui.watches.choice_ended", nil), Cmd: pick(opts(storage.HoldEnded))},
		confirm.Choice{Key: "p", Label: i18n.T("tui.watches.choice_provider", nil), Cmd: pick(opts(watch.MarkProvider))},
	)
	if t.Hold != "" || t.Provider {
		choices = append(choices, confirm.Choice{Key: "c", Label: i18n.T("tui.watches.choice_clear", nil), Cmd: pick(opts(""))})
	}
	mark := i18n.T("tui.watches.no_mark", nil)
	switch {
	case t.Hold != "":
		mark = markLabel(t.Hold)
	case t.Provider:
		mark = markLabel(watch.MarkProvider)
	}
	message := t.Title + ": " + mark
	if t.Suggested != "" {
		message += "\n" + i18n.T("library.hold.suggested", map[string]string{"mark": markLabel(t.Suggested), "why": t.Why})
	}
	message += "\n\n" + i18n.T("tui.watches.hold_help", nil)
	d.Choose(i18n.T("tui.watches.hold_title", nil), message, behind, choices...)
}

// HoldLabel is the label of the loading of a hold.
func HoldLabel(opts watch.HoldOptions, title string) string {
	switch opts.Mark {
	case storage.HoldHiatus, storage.HoldEnded:
		return i18n.T("tui.watches.holding", map[string]string{"title": title})
	case "":
		return i18n.T("tui.watches.clearing_marks", map[string]string{"title": title})
	}
	return i18n.T("tui.watches.marking", map[string]string{"title": title})
}

// Hold marks the target through the watches' manager, the notification says what it did.
func Hold(ctx context.Context, opts watch.HoldOptions, title string) (string, error) {
	m, err := Connect(ctx)
	if err != nil {
		return "", err
	}
	return hold(ctx, m, opts, title)
}

func hold(ctx context.Context, m watch.Manager, opts watch.HoldOptions, title string) (string, error) {
	res, err := m.Hold(ctx, opts)
	if err != nil {
		return "", err
	}
	msg := i18n.T("library.hold.done", map[string]string{"title": title, "mark": markLabel(opts.Mark)})
	if opts.Mark == "" {
		msg = i18n.T("tui.watches.cleared_marks", map[string]string{"title": title})
	}
	if res.Check != nil && res.Check.NewChapters > 0 {
		msg = i18n.N("tui.watches.hold_got_new", res.Check.NewChapters, map[string]string{"done": msg})
	}
	if res.CheckError != "" {
		msg = i18n.T("tui.watches.hold_check_failed", map[string]string{"done": msg, "error": res.CheckError})
	}
	return msg, nil
}
