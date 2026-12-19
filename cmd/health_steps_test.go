package cmd

import (
	"testing"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

func TestStepCommand(t *testing.T) {
	for _, c := range []struct {
		step health.Action
		want string
	}{
		{health.Action{Kind: health.ActionRelink, Watch: 5}, "mangal watch move 5 <provider>"},
		{health.Action{Kind: health.ActionRelink, Watch: 8, Provider: "p", MangaID: "a b"}, "mangal watch move 8 p --id 'a b'"},
		{health.Action{Kind: health.ActionHold, Watch: 4}, "mangal watch hold 4 --clear"},
		{health.Action{Kind: health.ActionHold, Manga: 3, Mark: "ended"}, "mangal library hold 3 ended --no-check"},
		{health.Action{Kind: health.ActionWatch, Title: "Dungeon Odyssey"}, "mangal watch add <provider> 'Dungeon Odyssey'"},
		{health.Action{Kind: health.ActionWatch, Provider: "p", MangaID: "k", Gaps: true}, "mangal watch add p --id k --gaps"},
		{health.Action{Kind: health.ActionLink, Manga: 6, Source: metadata.IDCodeAnilist}, "mangal library bind 6 --anilist <id>"},
		{health.Action{Kind: health.ActionBackups, Manga: 1, Links: library.Links{metadata.IDCodeMyAnimeList: "m", metadata.IDCodeKitsu: "k"}}, "mangal library bind 1 --kitsu k --mal m"},
		{health.Action{Kind: health.ActionDismissPick, Manga: 5, Source: storage.PickSource}, "mangal library source --anilist 5 --dismiss"},
		{health.Action{Kind: health.ActionEdit, Watch: 6, Key: health.EditSchedule}, "mangal watch set 6 --schedule ''"},
		{health.Action{Kind: health.ActionEdit, Watch: 1, Key: health.EditSkip, Value: "3,4"}, "mangal watch set 1 --skip 3,4"},
		{health.Action{Kind: health.ActionFindings, Checks: []string{"W7", "A2"}, Network: true}, "mangal health --network --only W7,A2"},
		{health.Action{Kind: health.ActionLogin, Source: metadata.IDCodeKitsu}, "mangal kitsu"},
		{health.Action{Kind: health.ActionMark}, "mangal library scan --mark"},
		{health.Action{Kind: health.ActionUseVersion, Manga: 2, Paths: []string{"/lib/M/[0001.0] One.cbz"}}, "mangal library rm 2 '[0001.0] One.cbz'"},
	} {
		if got := stepCommand(c.step); got != c.want {
			t.Errorf("%+v: %q, want %q", c.step, got, c.want)
		}
	}
}
