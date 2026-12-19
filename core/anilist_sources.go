package core

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// SourcesReq links the library mangas without a source (Mangas, none: every one) to the
// MangaDex manga whose own AniList link is theirs, as library move does: one found is
// linked, several are a pick (saved, never chosen), none is listed. One whose folder is
// under another provider's directory is linked (its folder moving) only when Mangas names
// it, else listed. Choice links the pick's candidate with that MangaDex id (one manga in
// Mangas).
type SourcesReq struct {
	Mangas []int64 `json:"mangas,omitempty"`
	Choice string  `json:"choice,omitempty"`
}

func (SourcesReq) Kind() Kind { return KindSources }

// SourceResult is a library manga without a source and what its AniList id found.
type SourceResult struct {
	Manga   int64  `json:"manga"`
	Title   string `json:"title"`
	AniList string `json:"anilist"`
	// Provider and To are the manga linked (one found, or the Choice), empty when none.
	Provider string              `json:"provider,omitempty"`
	To       mangadata.MangaInfo `json:"to,omitzero"`
	// Candidates are the mangas to pick from (several found), Dismissed when that pick was.
	Candidates []storage.LinkCandidate `json:"candidates,omitempty"`
	Dismissed  bool                    `json:"dismissed,omitempty"`
	// Err is why it can't be linked (the search failed, the manga is another's already).
	Err string `json:"error,omitempty"`
	// Elsewhere is the provider directory its folder is under when that isn't the found
	// manga's (not linked: not asked for by id, or several found). Folder is where a linked one's folder moves (relative to the
	// download directory), Watch the watch re-linked.
	Elsewhere string `json:"elsewhere,omitempty"`
	Folder    string `json:"folder,omitempty"`
	Watch     int64  `json:"watch,omitempty"`
	// Outcome is where a linked one lands and why (the same as a move's), its Dir
	// relative to the download directory.
	Outcome *library.Outcome `json:"outcome,omitempty"`
}

// SourcesDetail is a SourcesReq's plan: each manga's result and how many of each.
type SourcesDetail struct {
	Results []SourceResult `json:"results"`
	Linked  int            `json:"linked"`
	Picks   int            `json:"picks"`
	None    int            `json:"none"`
	Failed  int            `json:"failed"`
	// Elsewhere: found, but the folder is under another provider's directory (not linked)
	Elsewhere int `json:"elsewhere"`
}

// Summary is "2 linked, 1 to pick, 3 not on MangaDex".
func (d SourcesDetail) Summary() string {
	parts := []string{fmt.Sprintf("%d linked", d.Linked), fmt.Sprintf("%d to pick", d.Picks), fmt.Sprintf("%d not on MangaDex", d.None)}
	if d.Elsewhere != 0 {
		parts = append(parts, fmt.Sprintf("%d in another provider's folder", d.Elsewhere))
	}
	if d.Failed != 0 {
		parts = append(parts, fmt.Sprintf("%d failed", d.Failed))
	}
	return strings.Join(parts, ", ")
}

func (r SourcesReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if r.Choice != "" && len(r.Mangas) != 1 {
		return nil, invalid("a choice is for one manga")
	}
	lib := c.env.Storage.Library()
	var mangas []storage.Manga
	if len(r.Mangas) == 0 {
		var err error
		if mangas, err = lib.Mangas(); err != nil {
			return nil, err
		}
	}
	for _, id := range r.Mangas {
		m, err := c.manga(id)
		if err != nil {
			return nil, err
		}
		if len(m.Sources) != 0 || library.AniListOf(m) == "" {
			return nil, invalid("library manga %d has a source or no AniList id", id)
		}
		mangas = append(mangas, m)
	}
	finder, err := c.env.SourceFinder()
	if err != nil {
		return nil, err
	}
	finder.Library = lib
	finds, err := finder.Find(ctx, mangas)
	if err != nil {
		return nil, err
	}
	mover, err := c.mover(ctx)
	if err != nil {
		return nil, err
	}
	var d SourcesDetail
	var plans []library.MovePlan
	// grouped: linked, picks, none, elsewhere, failed
	groups := make([][]string, 5)
	for _, f := range finds {
		res := SourceResult{Manga: f.Manga.ID, Title: f.Manga.Title, AniList: f.AniList, Err: f.Err}
		to := f.Match()
		if r.Choice != "" {
			i := slices.IndexFunc(f.Found, func(m mangadata.Manga) bool { return m.Info().ID == r.Choice })
			if i < 0 {
				return nil, invalid("%s isn't a MangaDex manga with AniList %s", r.Choice, f.AniList)
			}
			to = f.Found[i]
		}
		head := fmt.Sprintf("%d %s", f.Manga.ID, f.Manga.Title)
		switch {
		case res.Err != "":
		// a folder under another provider's directory moves only for a manga asked for by id
		case f.Elsewhere != "" && (len(r.Mangas) == 0 || to == nil):
			d.Elsewhere++
			res.Elsewhere = f.Elsewhere
			groups[3] = append(groups[3], fmt.Sprintf("%s: its folder is under %s, not MangaDex's: link it on its own (library source --anilist %d) to move it, or move it to %s", head, f.Elsewhere, f.Manga.ID, f.Elsewhere))
		case to != nil:
			mp, err := mover.PlanMove(ctx, f.Manga, f.Provider, to, library.MoveOptions{})
			if err != nil {
				res.Err = err.Error()
				break
			}
			res.Provider, res.To = f.Provider.ID, mp.To
			plans = append(plans, mp)
			d.Linked++
			groups[0] = append(groups[0], fmt.Sprintf("%s: link MangaDex %q (%s)", head, mp.To.Title, mp.To.ID))
			if mp.Dir != mp.From {
				res.Folder = c.rel(mp.Dir)
				groups[0] = append(groups[0], "  folder to "+res.Folder)
			}
			if mp.Outcome != nil {
				o := *mp.Outcome
				o.Dir = c.rel(o.Dir)
				res.Outcome = &o
			}
			if mp.Watch != nil {
				res.Watch = mp.Watch.ID
				groups[0] = append(groups[0], fmt.Sprintf("  watch %d re-linked", mp.Watch.ID))
			}
		case f.Pick != nil:
			res.Candidates, res.Dismissed = f.Pick.Candidates, f.Pick.Dismissed
			d.Picks++
			what := "pick one"
			if f.Pick.Dismissed {
				what = "dismissed pick"
			}
			groups[1] = append(groups[1], fmt.Sprintf("%s: %s, %d MangaDex mangas have AniList %s:", head, what, len(f.Found), f.AniList))
			for _, c := range f.Pick.Candidates {
				groups[1] = append(groups[1], "  "+library.CandidateLine(c))
			}
		default:
			d.None++
			groups[2] = append(groups[2], fmt.Sprintf("%s: no MangaDex manga with AniList %s, link one: move it to a provider", head, f.AniList))
		}
		if res.Err != "" {
			d.Failed++
			groups[4] = append(groups[4], fmt.Sprintf("%s: %s", head, res.Err))
		}
		d.Results = append(d.Results, res)
	}
	lines := append([]string{d.Summary()}, slices.Concat(groups...)...)
	sum := Text{"plan.summary.sources", map[string]string{"n": strconv.Itoa(len(plans))}}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Nothing: len(plans) == 0, Detail: d},
		tables: append(append([]string{}, libraryTables...), watchTables...),
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			n := 0
			defer func() { res.Detail = n }()
			return c.journaled(ctx, "move", summary, res, func(j library.Journal) error {
				mover.Journal = j
				for i, mp := range plans {
					report(ctx, library.Progress{Message: "linking", Done: i + 1, Total: len(plans), Item: mp.Manga.Title})
					if err := mover.ApplyMoveContext(ctx, mp); err != nil {
						return err
					}
					n++
				}
				return nil
			})
		},
	}, nil
}
