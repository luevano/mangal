package core

import (
	"context"
	"slices"
	"strconv"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// MigrateReq moves the data under old provider ids (renamed providers) to the current
// ones: index rows, downloads, reads, watches and the .libmangal.json files; the old
// cache is dropped. Folders keep their names, but an old provider tag ("[mpid-N]") becomes
// the current one ("[mangaplus-N]").
type MigrateReq struct{}

func (MigrateReq) Kind() Kind { return KindMigrate }

// MigrateDetail is a MigrateReq's plan (library.Migration), its paths relative to the
// download directory.
type MigrateDetail struct {
	OldIDs  []storage.OldID     `json:"old_ids"`
	Markers []library.OldMarker `json:"markers"`
	Tags    []library.Rename    `json:"tags"`
}

func (c *Core) migrateDetail(m library.Migration) MigrateDetail {
	d := MigrateDetail{OldIDs: slices.Clone(m.OldIDs), Markers: slices.Clone(m.Markers), Tags: slices.Clone(m.Tags)}
	for i := range d.Markers {
		d.Markers[i].Dir = c.rel(d.Markers[i].Dir)
	}
	for i := range d.Tags {
		d.Tags[i].From, d.Tags[i].To = c.rel(d.Tags[i].From), c.rel(d.Tags[i].To)
	}
	return d
}

func (MigrateReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	files, err := c.existingFiles()
	if err != nil {
		return nil, err
	}
	loaders, err := c.env.Loaders()
	if err != nil {
		return nil, err
	}
	migration, err := library.FindMigration(ctx, c.env.FS, c.env.Storage, files.Root, c.env.ProviderDirs(), loaders)
	if err != nil {
		return nil, err
	}
	tables := append(append(append([]string{}, libraryTables...), watchTables...), readTables...)
	if migration.Empty() {
		var lines planTexts
		lines.msgs(tx("plan.line.migrate.nothing"))
		return &prepared{plan: Plan{Lines: lines.en, LineCodes: lines.codes, Nothing: true, Detail: c.migrateDetail(migration)}, tables: tables}, nil
	}
	sum := Text{"plan.summary.migrate", map[string]string{"ids": strconv.Itoa(len(migration.OldIDs)), "markers": strconv.Itoa(len(migration.Markers)), "tags": strconv.Itoa(len(migration.Tags))}}
	summary := sum.String()
	var lines planTexts
	lines.msgs(migration.Texts()...)
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: c.migrateDetail(migration)},
		tables: tables,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "migrate", summary, res, func(j library.Journal) error {
				m := migration
				return m.ApplyTo(ctx, c.env.FS, j, c.env.Storage, files.Modes)
			})
		},
	}, nil
}
