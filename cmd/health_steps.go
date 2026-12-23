package cmd

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/storage"
)

// linkFlags are library bind's flags of the metadata sources.
var linkFlags = map[metadata.IDCode]string{
	metadata.IDCodeAnilist:      "--anilist",
	metadata.IDCodeKitsu:        "--kitsu",
	metadata.IDCodeMyAnimeList:  "--mal",
	metadata.IDCodeMangaUpdates: "--mangaupdates",
}

// removeNames are library bind --remove's names of the sources.
var removeNames = map[metadata.IDCode]string{
	metadata.IDCodeAnilist:      "anilist",
	metadata.IDCodeKitsu:        "kitsu",
	metadata.IDCodeMyAnimeList:  "mal",
	metadata.IDCodeMangaUpdates: "mangaupdates",
}

// backupOrder is the order of the backup links in a bind command.
var backupOrder = []metadata.IDCode{metadata.IDCodeKitsu, metadata.IDCodeMyAnimeList, metadata.IDCodeMangaUpdates}

// loginCommands log in to each metadata source again.
var loginCommands = map[metadata.IDCode]string{
	metadata.IDCodeAnilist:     "mangal anilist login",
	metadata.IDCodeKitsu:       "mangal kitsu",
	metadata.IDCodeMyAnimeList: "mangal myanimelist login",

	metadata.IDCodeMangaUpdates: "mangal mangaupdates",
}

// stepCommand is the command that does a finding's step, "" for a kind the CLI has none of.
func stepCommand(a health.Action) string {
	id := func(n int64) string { return strconv.FormatInt(n, 10) }
	or := func(s, placeholder string) string {
		if s == "" {
			return placeholder
		}
		return quote(s)
	}
	var c []string
	switch a.Kind {
	case health.ActionLink, health.ActionPick:
		c = []string{"mangal library bind", id(a.Manga)}
		if a.Source != "" {
			id := "<id>"
			if len(a.IDs) != 0 {
				id = quote(a.IDs[0])
			}
			c = append(c, linkFlags[a.Source], id)
		}
	case health.ActionUnlink:
		c = []string{"mangal library bind", id(a.Manga), "--remove", removeNames[a.Source]}
	case health.ActionDismissPick:
		if a.Source == storage.PickSource {
			c = []string{"mangal library source --anilist", id(a.Manga), "--dismiss"}
		} else {
			c = []string{"mangal library bind", id(a.Manga), "--dismiss"}
		}
	case health.ActionBackups:
		if a.Manga == 0 {
			return "mangal library bind --backups"
		}
		c = []string{"mangal library bind", id(a.Manga)}
		for _, code := range backupOrder {
			if v, ok := a.Links[code]; ok {
				c = append(c, linkFlags[code], quote(v))
			}
		}
	case health.ActionSources:
		if a.Manga != 0 {
			return "mangal library source --anilist " + id(a.Manga)
		}
		return "mangal library source --anilist"
	case health.ActionResume:
		c = []string{"mangal watch resume", id(a.Watch)}
	case health.ActionPause:
		c = []string{"mangal watch pause", id(a.Watch)}
	case health.ActionWatch:
		c = []string{"mangal watch add", or(a.Provider, "<provider>")}
		if a.MangaID != "" {
			c = append(c, "--id", quote(a.MangaID))
		} else {
			c = append(c, quote(a.Title))
		}
		if a.Gaps {
			c = append(c, "--gaps")
		}
	case health.ActionMerge:
		c = []string{"mangal library merge"}
		for _, m := range a.Mangas {
			c = append(c, id(m))
		}
	case health.ActionMark:
		switch {
		case a.Manga != 0:
			c = []string{"mangal library mark", id(a.Manga)}
		case len(a.Mangas) != 0:
			c = []string{"mangal library mark"}
			for _, m := range a.Mangas {
				c = append(c, id(m))
			}
		default:
			return "mangal library scan --mark"
		}
	case health.ActionForget:
		c = []string{"mangal library rm", id(a.Manga)}
	case health.ActionScan:
		return "mangal library scan"
	case health.ActionCheckIDs:
		return "mangal library scan --check"
	case health.ActionRename:
		if a.Manga != 0 {
			c = []string{"mangal library bind", id(a.Manga), "--rename"}
		} else {
			return "mangal library rename"
		}
	case health.ActionEmptyTrash:
		return "mangal library trash empty"
	case health.ActionTrash:
		return "mangal library trash"
	case health.ActionHold:
		mark := []string{a.Mark}
		if a.Mark == "" {
			mark = []string{"--clear"}
		}
		if a.Watch != 0 {
			c = append([]string{"mangal watch hold", id(a.Watch)}, mark...)
		} else {
			c = append(append([]string{"mangal library hold", id(a.Manga)}, mark...), "--no-check")
		}
	case health.ActionMove:
		c = []string{"mangal library move", id(a.Manga), or(a.Provider, "<provider>")}
		if a.MangaID != "" {
			c = append(c, "--id", quote(a.MangaID))
		}
	case health.ActionRelink:
		c = []string{"mangal watch move", id(a.Watch), or(a.Provider, "<provider>")}
		if a.MangaID != "" {
			c = append(c, "--id", quote(a.MangaID))
		}
	case health.ActionCheck:
		c = []string{"mangal watch check"}
		if a.Watch != 0 {
			c = append(c, id(a.Watch))
		} else {
			c = append(c, "--provider", quote(a.Provider))
		}
		if a.Gaps {
			c = append(c, "--gaps")
		}
	case health.ActionLog:
		if a.Watch != 0 {
			c = []string{"mangal watch log --watch", id(a.Watch)}
		} else {
			c = []string{"mangal watch log --provider", quote(a.Provider)}
		}
	case health.ActionEdit:
		value := a.Value
		switch {
		case a.Key == health.EditSchedule && value == "":
			value = "''"
		case value == "":
			value = "<id>"
		default:
			value = quote(value)
		}
		c = []string{"mangal watch set", id(a.Watch), "--" + a.Key, value}
	case health.ActionFindings:
		c = []string{"mangal health"}
		if a.Network {
			c = append(c, "--network")
		}
		c = append(c, "--only", strings.Join(a.Checks, ","))
	case health.ActionMigrate:
		return "mangal migrate"
	case health.ActionUpgrade:
		return "mangal library upgrade"
	case health.ActionOrigin:
		c = []string{"mangal library origin", id(a.Manga), quote(a.Provider)}
	case health.ActionLookUpIDs:
		c = []string{"mangal library ids", id(a.Manga), "--provider", quote(a.Provider)}
	case health.ActionUseVersion:
		c = []string{"mangal library rm", id(a.Manga)}
		if len(a.Paths) != 0 {
			c = append(c, quote(filepath.Base(a.Paths[0])))
		}
	case health.ActionDelete:
		c = []string{"rm"}
		for _, p := range a.Paths {
			c = append(c, quote(p))
		}
	case health.ActionConfigClean:
		return "mangal config clean"
	case health.ActionConfigSet:
		c = []string{"mangal config set", a.Key, or(a.Value, "<value>")}
	case health.ActionLogin:
		return loginCommands[a.Source]
	case health.ActionWebhook:
		return "mangal notify webhook"
	case health.ActionUpdateProviders:
		return "mangal providers up"
	default:
		return ""
	}
	return strings.Join(c, " ")
}

// stepCommands are the commands of the steps, without the kinds the CLI has none of.
func stepCommands(steps []health.Action) []string {
	var out []string
	for _, s := range steps {
		if c := stepCommand(s); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// dryRunKinds are the steps whose commands only list what they'd do without --apply.
var dryRunKinds = []string{health.ActionLink, health.ActionPick, health.ActionUnlink, health.ActionDismissPick, health.ActionBackups,
	health.ActionSources, health.ActionMerge, health.ActionMark, health.ActionRename, health.ActionMove, health.ActionMigrate,
	health.ActionUpgrade, health.ActionOrigin, health.ActionLookUpIDs, health.ActionConfigClean, health.ActionForget, health.ActionUseVersion}

// quote quotes a command argument for a shell when it needs it.
func quote(arg string) string {
	if arg != "" && !strings.ContainsFunc(arg, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:/@+=,", r))
	}) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}
