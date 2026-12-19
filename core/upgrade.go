package core

import (
	"context"
	"fmt"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// UpgradeReq gives the chapters of a library manga (0: of every one) what they lack of
// the chapter metadata schema (Library.Upgrade lists it). Only the database changes, so
// undoing it restores the snapshot.
type UpgradeReq struct {
	Manga int64 `json:"manga,omitempty"`
}

func (UpgradeReq) Kind() Kind { return KindUpgrade }

// planUpgrade is the full upgrade plan of the library manga, 0: of every one.
func (c *Core) planUpgrade(manga int64) (library.UpgradePlan, error) {
	var mangas []storage.Manga
	if manga != 0 {
		m, err := c.manga(manga)
		if err != nil {
			return library.UpgradePlan{}, err
		}
		mangas = []storage.Manga{m}
	} else {
		var err error
		if mangas, err = c.env.Storage.Library().Mangas(); err != nil {
			return library.UpgradePlan{}, err
		}
	}
	loaders, err := c.env.Loaders()
	if err != nil {
		return library.UpgradePlan{}, err
	}
	plan, err := library.PlanUpgrade(c.env.Storage.Library(), mangas, library.SiteProviders(loaders))
	for _, m := range plan.Mangas {
		for i, p := range m.NoSourceID {
			_, _, ok := libmangal.FindLoader(loaders, p.Provider)
			m.NoSourceID[i].NotInstalled = !ok
		}
	}
	return plan, err
}

func (r UpgradeReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	plan, err := c.planUpgrade(r.Manga)
	if err != nil {
		return nil, err
	}
	p := Plan{Detail: UpgradePlanOf(plan.Summary())}
	var lines planTexts
	for _, k := range plan.Kinds {
		lines.msgs(tx("plan.line.upgrade.kind", "what", k.What, "n", strconv.Itoa(k.Chapters), "mangas", i18n.N("plan.summary.part.mangas", k.Mangas, nil)))
	}
	p.Lines, p.LineCodes = lines.en, lines.codes
	if plan.Unfillable != 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%s without a provider manga to give (their manga has no source: library move, watch add)",
			stringutil.Quantify(plan.Unfillable, "chapter", "chapters")))
	}
	chapters := plan.ChapterCount()
	if chapters == 0 {
		p.Nothing = true
		lines.msgs(tx("plan.line.upgrade.nothing"))
		p.Lines, p.LineCodes = lines.en, lines.codes
		return &prepared{plan: p, tables: libraryTables}, nil
	}
	// the mangas' count is its own message in an arg
	p.say(Text{"plan.summary.upgrade", map[string]string{"n": strconv.Itoa(chapters), "mangas": i18n.N("plan.summary.part.mangas", len(plan.Mangas), nil)}})
	if r.Manga != 0 && len(plan.Mangas) == 1 {
		p.say(Text{"plan.summary.upgrade_one", map[string]string{"n": strconv.Itoa(chapters), "title": plan.Mangas[0].Title}})
	}
	return &prepared{
		plan:   p,
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, string(KindUpgrade), p.Summary, res, func(library.Journal) error {
				if err := library.ApplyUpgrade(ctx, c.env.FS, c.env.Storage.Library(), plan); err != nil {
					return err
				}
				for _, m := range plan.Mangas {
					if len(m.Chapters) != 0 {
						opts.lineMsg(res, tx("plan.line.upgrade.done", "n", strconv.Itoa(len(m.Chapters)), "title", m.Title), false)
					}
				}
				res.Detail = chapters
				return nil
			})
		},
	}, nil
}
