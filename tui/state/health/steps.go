package health

import (
	"slices"
	"strings"

	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
)

// stepWhere is where the TUI does a finding's step: the screen, then the action (not the
// key: each screen's help has it), "" when the TUI has none.
func stepWhere(a health.Action) string {
	switch a.Kind {
	case health.ActionLink, health.ActionPick, health.ActionUnlink, health.ActionBackups:
		return i18n.T("tui.health.where.links", nil)
	case health.ActionDismissPick, health.ActionSources:
		return i18n.T("tui.health.where.pick", nil)
	case health.ActionResume, health.ActionPause:
		return i18n.T("tui.health.where.pause", nil)
	case health.ActionWatch:
		if a.MangaID == "" {
			return i18n.T("tui.health.where.watch_search", nil)
		}
		return i18n.T("tui.health.where.watch", nil)
	case health.ActionMerge:
		return i18n.T("tui.health.where.merge", nil)
	case health.ActionMark:
		return i18n.T("tui.health.where.apply", nil)
	case health.ActionForget:
		return i18n.T("tui.health.where.forget", nil)
	case health.ActionUseVersion:
		return i18n.T("tui.health.where.use_version", nil)
	case health.ActionVersionFiles:
		return i18n.T("tui.health.where.apply", nil)
	case health.ActionScan, health.ActionCheckIDs:
		return i18n.T("tui.health.where.scan", nil)
	case health.ActionRename:
		return i18n.T("tui.health.where.rename", nil)
	case health.ActionEmptyTrash, health.ActionTrash:
		return i18n.T("tui.health.where.trash", nil)
	case health.ActionHold:
		if a.Watch == 0 {
			return i18n.T("tui.health.where.hold", nil)
		}
		return i18n.T("tui.health.where.hold_watch", nil)
	case health.ActionMove:
		return i18n.T("tui.health.where.move", nil)
	case health.ActionRelink:
		return i18n.T("tui.health.where.relink", nil)
	case health.ActionCheck:
		if a.Gaps {
			return i18n.T("tui.health.where.fill_gaps", nil)
		}
		return i18n.T("tui.health.where.check", nil)
	case health.ActionLog:
		return i18n.T("tui.health.where.log", nil)
	case health.ActionEdit:
		return i18n.T("tui.health.where.edit", map[string]string{"key": strings.ReplaceAll(a.Key, "-", " ")})
	case health.ActionFindings:
		return i18n.T("tui.health.where.findings", map[string]string{"checks": strings.Join(a.Checks, ", ")})
	case health.ActionMigrate:
		return i18n.T("tui.health.where.migrate", nil)
	case health.ActionUpgrade:
		return i18n.T("tui.health.where.upgrade", nil)
	case health.ActionOrigin:
		return i18n.T("tui.health.where.origin", nil)
	case health.ActionLookUpIDs:
		return i18n.T("tui.health.where.look_up_ids", nil)
	case health.ActionLogin, health.ActionWebhook:
		return i18n.T("tui.health.where.accounts", nil)
	case health.ActionConfigSet, health.ActionConfigClean:
		return i18n.T("tui.health.where.config", nil)
	}
	return ""
}

// stepsWhere are the places of the steps, once each.
func stepsWhere(steps []health.Action) []string {
	var out []string
	for _, a := range steps {
		if w := stepWhere(a); w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}
