package health

import (
	"fmt"
	"slices"
	"strings"

	"github.com/luevano/mangal/v5/health"
)

// stepWhere is where the TUI does a finding's step: the screen, then the action (not the
// key: each screen's help has it), "" when the TUI has none.
func stepWhere(a health.Action) string {
	switch a.Kind {
	case health.ActionLink, health.ActionPick, health.ActionUnlink, health.ActionBackups:
		return "library: links"
	case health.ActionDismissPick, health.ActionSources:
		return "health: pick"
	case health.ActionResume, health.ActionPause:
		return "watches: pause/resume"
	case health.ActionWatch:
		if a.MangaID == "" {
			return "mangas (a provider's search): watch"
		}
		return "health: add a watch"
	case health.ActionMerge:
		return "library: duplicates only, merge (into the keep)"
	case health.ActionMark:
		return "health: apply fix"
	case health.ActionForget:
		return "library: delete (forget it)"
	case health.ActionUseVersion:
		return "library manga: delete the chapter (a version takes over)"
	case health.ActionVersionFiles:
		return "health: apply fix"
	case health.ActionScan, health.ActionCheckIDs:
		return "library: scan"
	case health.ActionRename:
		return "health: apply fix, or enter (the rename screen: pick the renames)"
	case health.ActionEmptyTrash, health.ActionTrash:
		return "library: trash"
	case health.ActionHold:
		if a.Watch == 0 {
			return "library: hold"
		}
		return "watches: hold"
	case health.ActionMove:
		return "library: move to a provider"
	case health.ActionRelink:
		return "watches: re-link manga"
	case health.ActionCheck:
		if a.Gaps {
			return "watches: fill gaps"
		}
		return "watches: check now"
	case health.ActionLog:
		return "watches: details"
	case health.ActionEdit:
		return fmt.Sprintf("watches: edit (%s)", strings.ReplaceAll(a.Key, "-", " "))
	case health.ActionFindings:
		return "health: " + strings.Join(a.Checks, ", ")
	case health.ActionMigrate:
		return "home: migrate"
	case health.ActionUpgrade:
		return "library: upgrade"
	case health.ActionOrigin:
		return "health L12: set source manga"
	case health.ActionLookUpIDs:
		return "health L12: look up ids"
	case health.ActionLogin, health.ActionWebhook:
		return "accounts"
	case health.ActionConfigSet, health.ActionConfigClean:
		return "home: config"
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
