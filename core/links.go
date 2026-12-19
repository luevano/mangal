package core

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// MoveReq changes the library manga's source to the provider's manga To (found by the
// caller): it becomes its current source, the folder and title follow the settings
// (library.Outcome: the provider's directory, the name the templates give, the new title),
// its watch and bindings follow. SourceOnly keeps the title and the folder's name.
type MoveReq struct {
	Manga    int64                  `json:"manga"`
	Provider libmangal.ProviderInfo `json:"-"`
	To       mangadata.Manga        `json:"-"`
	// Full is the default now, kept for older callers.
	Full       bool `json:"full,omitempty"`
	SourceOnly bool `json:"source_only,omitempty"`
}

func (MoveReq) Kind() Kind { return KindMove }

func (c *Core) mover(ctx context.Context) (library.Mover, error) {
	if _, err := c.existingFiles(); err != nil {
		return library.Mover{}, err
	}
	return c.namer(), nil
}

// namer is mover without the download directory's check: for library.Mover.Outcome.
func (c *Core) namer() library.Mover {
	return library.Mover{
		Files:        c.files(),
		ProviderDirs: c.env.ProviderDirs(),
		ProviderName: c.env.ProviderName,
		MangaName:    c.env.MangaName,
		Metadata:     c.env.Metadata,
	}
}

func (r MoveReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if r.To == nil || r.Provider.ID == "" {
		return nil, invalid("no manga to move to")
	}
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	mover, err := c.mover(ctx)
	if err != nil {
		return nil, err
	}
	mp, err := mover.PlanMove(ctx, m, r.Provider, r.To, library.MoveOptions{SourceOnly: r.SourceOnly})
	if err != nil {
		return nil, err
	}
	sum := Text{"plan.summary.move", map[string]string{"manga": strconv.FormatInt(mp.Manga.ID, 10), "title": mp.Manga.Title, "provider": mp.Provider.ID, "id": mp.To.ID}}
	summary := sum.String()
	var lines planTexts
	lines.msgs(mp.Texts()...)
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: mp},
		tables: append(append([]string{}, libraryTables...), watchTables...),
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "move", summary, res, func(j library.Journal) error {
				mover.Journal = j
				return mover.ApplyMoveContext(ctx, mp)
			})
		},
	}, nil
}

// LinkReq links a library manga to metadata sources (Links: source code → id, "" removes
// the link), checking the ids first. Rename and Watches also do what the links imply: the
// folder name the template gives, the bindings of its watches on other providers. Primary
// makes a source (linked, or in Links) the one the downloads and the folder name follow.
type LinkReq struct {
	Manga   int64         `json:"manga"`
	Links   library.Links `json:"links"`
	Rename  bool          `json:"rename,omitempty"`
	Watches bool          `json:"watches,omitempty"`
	Primary lmmeta.IDCode `json:"primary,omitempty"`
}

func (LinkReq) Kind() Kind { return KindLink }

// LinkChecked is an id checked before linking it: its metadata, nil when it couldn't be
// checked (MyAnimeList without an API client).
type LinkChecked struct {
	Code lmmeta.IDCode
	ID   string
	Meta lmmeta.Metadata `json:"-"`
	// Found is Meta's String, empty when not checked (Meta isn't sent over the API).
	Found string
}

// LinkDetail is a link's plan: the ids checked and the library's plan.
type LinkDetail struct {
	Checked []LinkChecked
	Plan    library.LinkPlan
	// Renames and BindsWatches are the implied changes the request does.
	Renames, BindsWatches bool
}

func (c *Core) linker(ctx context.Context) (library.Linker, error) {
	files := c.files()
	loaders, err := c.env.Loaders()
	if err != nil {
		return library.Linker{}, err
	}
	return library.Linker{Files: files, Loaders: loaders, MangaName: c.env.MangaName, Metadata: c.env.Metadata}, nil
}

func (r LinkReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	var d LinkDetail
	for _, src := range client.MetadataSources {
		id, ok := r.Links[src.Code]
		if !ok || id == "" {
			continue
		}
		report(ctx, library.Progress{Message: fmt.Sprintf("checking %s %s", src.Name, id)})
		meta, err := c.env.CheckLink(ctx, src.Code, id)
		if err != nil {
			return nil, err
		}
		checked := LinkChecked{Code: src.Code, ID: id, Meta: meta}
		if meta != nil {
			checked.Found = meta.String()
		}
		d.Checked = append(d.Checked, checked)
	}
	linker, err := c.linker(ctx)
	if err != nil {
		return nil, err
	}
	report(ctx, library.Progress{Message: "planning"})
	lp, err := linker.PlanLinks(ctx, m, r.Links, library.PlanOptions{Primary: r.Primary})
	if err != nil {
		return nil, err
	}
	d.Plan = lp
	tables := libraryTables
	if r.Watches || len(lp.Watches) != 0 {
		tables = append(append([]string{}, libraryTables...), watchTables...)
	}
	// the variants are the same links with or without what they imply
	var build func(r LinkReq) *prepared
	build = func(r LinkReq) *prepared {
		d := d
		// an added manga's folder isn't there to rename: its plan follows the links instead
		added := m.State == storage.StateAdded
		opts := library.LinkOptions{Rename: r.Rename && !added, Watches: r.Watches}
		d.Renames = opts.Rename && lp.Rename != nil && lp.Rename.Skip == ""
		d.BindsWatches = opts.Watches && len(lp.Watches) != 0
		var lines planTexts
		lines.msgs(lp.Texts()...)
		if d.Renames {
			lines.msgs(tx("plan.line.link.rename", "name", filepath.Base(lp.Rename.To)))
		}
		if d.BindsWatches {
			lines.msgs(tx("plan.line.link.bind_watches", "watches", strconv.Itoa(len(lp.Watches))))
		}
		sum := Text{"plan.summary.link", map[string]string{"manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
		summary := sum.String()
		return &prepared{
			plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Nothing: len(lp.Changes) == 0 && lp.Primary == "" && !d.Renames && !d.BindsWatches, Detail: d},
			tables: tables,
			apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
				return c.journaled(ctx, "link", summary, res, func(j library.Journal) error {
					linker.Journal = j
					if err := linker.ApplyLinksContext(ctx, lp, opts); err != nil || !added || len(m.Sources) == 0 {
						return err
					}
					return c.replanAdded(ctx, m.Sources[0].Provider, m.Sources[0].MangaID)
				})
			},
			vary: func(ch Change) (*prepared, bool) {
				v, ok := ch.(LinkReq)
				if !ok || v.Manga != r.Manga || v.Primary != r.Primary || !maps.Equal(v.Links, r.Links) {
					return nil, false
				}
				return build(v), true
			},
		}
	}
	return build(r), nil
}

// BackupsReq fills the Kitsu and MyAnimeList links of the library mangas (nil: all)
// linked to AniList; a link that differs is only replaced for the mangas of Replace (or
// every one with ReplaceAll).
type BackupsReq struct {
	Mangas     []int64 `json:"mangas,omitempty"`
	Replace    []int64 `json:"replace,omitempty"`
	ReplaceAll bool    `json:"replace_all,omitempty"`
}

func (BackupsReq) Kind() Kind { return KindBackups }

// BackupsDetail is what the backups found.
type BackupsDetail struct {
	Backups []library.Backup `json:"backups"`
	// Summary says what was found (BackupFinder.Summary), for the CLI.
	Summary string `json:"summary,omitempty"`
	// Fill and Conflicts count the links to fill and those that differ, ToSet the mangas
	// whose links would be set; Replace the mangas whose conflicts are replaced.
	Fill      int     `json:"fill"`
	Conflicts int     `json:"conflicts"`
	ToSet     int     `json:"to_set"`
	Replace   []int64 `json:"replace,omitempty"`
}

func (r BackupsReq) replace(id int64) bool {
	if r.ReplaceAll {
		return true
	}
	return slices.Contains(r.Replace, id)
}

func (r BackupsReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	lib := c.env.Storage.Library()
	var mangas []storage.Manga
	if r.Mangas == nil {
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
		mangas = append(mangas, m)
	}
	finder, err := c.env.BackupFinder()
	if err != nil {
		return nil, err
	}
	finder.Files = c.files()
	backups, err := finder.Find(ctx, mangas)
	if err != nil {
		return nil, err
	}
	linker, err := c.linker(ctx)
	if err != nil {
		return nil, err
	}
	return r.prepare(c, backups, finder.SummaryText(backups), linker), nil
}

// prepare is the plan of the backups found, its variants replace other links.
func (r BackupsReq) prepare(c *Core, backups []library.Backup, found i18n.Msg, linker library.Linker) *prepared {
	d := BackupsDetail{Backups: backups, Summary: found.String()}
	d.Fill, d.Conflicts, _, _ = library.BackupSummary(backups)
	var lines planTexts
	for _, b := range backups {
		for _, m := range b.Texts() {
			lines.msgs(library.Indent(m))
		}
		if len(b.Links(r.replace(b.Manga.ID))) != 0 {
			d.ToSet++
		}
		if len(b.Conflicts) != 0 && r.replace(b.Manga.ID) {
			d.Replace = append(d.Replace, b.Manga.ID)
		}
	}
	sum := Text{"plan.summary.backups", map[string]string{"n": strconv.Itoa(d.ToSet)}}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: append(lines.en, d.Summary), LineCodes: append(lines.codes, Text(found)), Nothing: d.ToSet == 0, Detail: d},
		tables: libraryTables,
		vary: func(ch Change) (*prepared, bool) {
			v, ok := ch.(BackupsReq)
			if !ok || !slices.Equal(v.Mangas, r.Mangas) {
				return nil, false
			}
			return v.prepare(c, backups, found, linker), true
		},
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			n := 0
			// Detail is how many mangas got their links
			defer func() { res.Detail = n }()
			return c.journaled(ctx, "link", summary, res, func(j library.Journal) error {
				linker.Journal = j
				for i, b := range backups {
					links := b.Links(r.replace(b.Manga.ID))
					if len(links) == 0 {
						continue
					}
					report(ctx, library.Progress{Message: "linking", Done: i + 1, Total: len(backups), Item: b.Manga.Title})
					plan, err := linker.PlanLinks(ctx, b.Manga, links, library.PlanOptions{NoImplied: true})
					if err != nil {
						return err
					}
					if err := linker.ApplyLinksContext(ctx, plan, library.LinkOptions{}); err != nil {
						return err
					}
					n++
				}
				return nil
			})
		},
	}
}

// KindDismissPick is dismissing a link pick.
const KindDismissPick Kind = "dismiss-pick"

// DismissPickReq dismisses the library manga's pick of the source (the ids its sources
// disagree on, or storage.PickSource's MangaDex mangas): nothing is linked and it isn't asked again until other ids are found.
// It isn't journaled, nothing is lost: linking one of the ids later settles it.
type DismissPickReq struct {
	Manga  int64         `json:"manga"`
	Source lmmeta.IDCode `json:"source"`
}

func (DismissPickReq) Kind() Kind { return KindDismissPick }

// DismissPickDetail is a DismissPickReq's plan: the pick dismissed, Title its library
// manga's.
type DismissPickDetail struct {
	LinkPick
	Title string `json:"title"`
}

func (r DismissPickReq) plan(_ context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	src, ok := client.MetadataSourceOf(r.Source)
	if r.Source == storage.PickSource {
		src.Name, ok = "MangaDex source", true
	}
	if !ok {
		return nil, invalid("no metadata source %q", r.Source)
	}
	lib := c.env.Storage.Library()
	pick, found, err := lib.LinkPick(m.ID, r.Source)
	if err != nil {
		return nil, err
	}
	if !found || pick.Dismissed {
		var lines planTexts
		lines.msgs(tx("plan.line.pick.none", "manga", strconv.FormatInt(m.ID, 10), "site", src.Name))
		return &prepared{plan: Plan{Lines: lines.en, LineCodes: lines.codes, Nothing: true}, tables: libraryTables}, nil
	}
	sum := Text{"plan.summary.dismiss_pick", map[string]string{"site": src.Name, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	summary := sum.String()
	var lines planTexts
	lines.msgs(nestTx("plan.line.pick.dismiss", "summary", i18n.Msg(sum), "ids", strings.Join(pick.IDs(), " or ")))
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: DismissPickDetail{LinkPick: LinkPickOf(pick), Title: m.Title}},
		tables: libraryTables,
		apply: func(context.Context, ApplyOpts, *OpResult) error {
			_, err := lib.DismissLinkPick(m.ID, r.Source)
			return err
		},
	}, nil
}
