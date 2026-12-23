package core

import (
	"cmp"
	"context"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"path/filepath"
	"slices"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/volumes"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// FillReq gets the unavailable chapters of a provider's manga (the id, else a search of
// Query) from another provider's manga (From, its Provider needed; the search defaults to
// the manga's title): those numbers of From's manga go into the manga's folder as its own
// chapters (client.Fill). Chapters narrows the numbers (a chapter selector: 1-2, 10-).
type FillReq struct {
	Provider, MangaID, Query string
	From                     RetitleFrom
	Chapters                 string
	// FromTitles are the numbers of the chapters named as From's manga does, the rest as the
	// manga's own provider; nil: its own names, one that's only the number giving way to From's.
	FromTitles []float32
	// ByVolume gets the chapters of a number that restarts each volume as chapters of their
	// own (FillPlan.Extra, those it adds); nil: when they do restart (volumes.Restart).
	ByVolume *bool
	// Cached takes the chapter lists mangal keeps (client.KeptChapters) before asking the
	// sites again, except Fresh's (provider ids).
	Cached bool
	Fresh  []string
	// Missing, when given, gets these chapters the library manga of Provider's MangaID lacks
	// instead of its unavailable ones (Chapters, ByVolume and FromTitles don't apply).
	Missing []VolumeChapterRef
}

// FillChapter is a chapter of a fill: Title is the file's, OwnTitle the manga's own provider's
// for it, FromTitle and URL the other provider's chapter's, Volume its volume (0: none).
type FillChapter struct {
	Number    float32 `json:"number"`
	Title     string  `json:"title"`
	OwnTitle  string  `json:"own_title,omitempty"`
	FromTitle string  `json:"from_title,omitempty"`
	// FromPlain: FromTitle is only the number ("Chapter 1")
	FromPlain bool    `json:"from_plain,omitempty"`
	URL       string  `json:"url,omitempty"`
	Volume    float32 `json:"volume,omitempty"`
}

func (c FillChapter) line() i18n.Msg {
	if c.Title == "" {
		return tx("plan.line.fill.chapter", "c_number", stringutil.FormatFloat32(c.Number))
	}
	return tx("plan.line.fill.chapter_titled", "c_number", stringutil.FormatFloat32(c.Number), "c_title", c.Title)
}

// fillLines are the lines of the chapters found, not found and downloaded, with the
// message of a found one (as it's got).
func (p FillPlan) fillLines(found string) []i18n.Msg {
	var out []i18n.Msg
	for _, ch := range p.Found {
		out = append(out, nestTx(found, "chapter", ch.line(), "provider", p.From.ID, "title", ch.FromTitle))
	}
	for _, ch := range p.NotFound {
		if p.From.ID == "" {
			out = append(out, nestTx("plan.line.fill.not_on_other", "chapter", ch.line()))
		} else {
			out = append(out, nestTx("plan.line.fill.not_on", "chapter", ch.line(), "provider", p.From.ID))
		}
	}
	return out
}

// FillPlan is what a fill gets: Found from From's manga, NotFound (From's manga doesn't
// have them), Downloaded (the folder has them). Job (or Download) gets Found.
type FillPlan struct {
	Provider, From   libmangal.ProviderInfo
	Manga, FromManga mangadata.MangaInfo
	// Folder is where the chapters go (the manga's folder).
	Folder                      string
	Found, NotFound, Downloaded []FillChapter
	// Extra are the chapters ByVolume adds (in Found or NotFound too when it's set): the
	// manga's numbers under two volumes.
	Extra []FillChapter
	// ByVolume is whether they're in the plan.
	ByVolume bool
	// Format is what the chapters are downloaded as (download.format).
	Format string
	// Listed are the chapter lists the plan comes from, one per site.
	Listed []client.Listing

	fill     client.Fill
	chapters []mangadata.Chapter
	options  libmangal.DownloadOptions
}

// Nothing is true when there's no chapter to get.
func (p FillPlan) Nothing() bool { return len(p.Found) == 0 }

// Lines are the plan in lines.
func (p FillPlan) Lines() []string { return i18n.Strings(p.Texts()) }

// Texts are Lines as messages of the dictionary.
func (p FillPlan) Texts() []i18n.Msg {
	var out []i18n.Msg
	if p.Folder != "" {
		out = append(out, tx("plan.line.fill.into", "folder", p.Folder))
	}
	out = append(out, p.fillLines("plan.line.fill.get")...)
	for _, ch := range p.Downloaded {
		out = append(out, nestTx("plan.line.fill.downloaded", "chapter", ch.line()))
	}
	if len(p.Found)+len(p.NotFound)+len(p.Downloaded) == 0 {
		out = append(out, tx("plan.line.fill.none"))
	}
	return out
}

// Title names the fill's job: "Dark Gathering: chapters 1-2 (2) from Mangapill".
func (p FillPlan) Title() string {
	what := "nothing"
	switch n := len(p.Found); n {
	case 0:
	case 1:
		what = "chapter " + stringutil.FormatFloat32(p.Found[0].Number)
	default:
		what = fmt.Sprintf("chapters %s-%s (%d)", stringutil.FormatFloat32(p.Found[0].Number), stringutil.FormatFloat32(p.Found[n-1].Number), n)
	}
	return fmt.Sprintf("%s: %s from %s", p.Manga.Title, what, p.From.Name)
}

// Job is the fill as a download job (jobs.FillSpec) of From's provider; origin is the
// screen that starts it.
func (p FillPlan) Job(origin string) jobs.Spec {
	return jobs.FillSpec(p.fill, p.FromManga.ID, p.chapters, p.options, p.Title(), origin)
}

// PlanFill plans a fill: the manga's unavailable chapter numbers (none of its chapters
// with the number can be downloaded) its folder doesn't have, matched by number on From's
// manga (the first available chapter with the number, as From's chapter list has them).
func (c *Core) PlanFill(ctx context.Context, req FillReq) (FillPlan, error) {
	switch {
	case req.Provider == "" || req.MangaID == "" && req.Query == "":
		return FillPlan{}, invalid("give the provider's manga to get the chapters for")
	case req.From.Provider == "":
		return FillPlan{}, invalid("give the provider to get the chapters from")
	case req.From.Provider == req.Provider:
		return FillPlan{}, invalid("the chapters come from another provider than %s", req.Provider)
	}
	if req.Missing != nil {
		return c.planMissing(ctx, req)
	}
	report(ctx, library.Progress{Message: "listing the chapters on " + req.Provider})
	ctx, lists := withLists(ctx, req.Cached, req.Fresh)
	hc, manga, chapters, release, err := c.env.ProviderChapters(ctx, req.Provider, req.MangaID, req.Query, "")
	if err != nil {
		return FillPlan{}, err
	}
	defer release()
	plan := FillPlan{Provider: hc.Info(), Manga: manga.Info(), Listed: lists.got}

	byNumber := map[float32][]mangadata.Chapter{}
	var unavailable []mangadata.Chapter
	for _, ch := range chapters {
		n := ch.Info().Number
		if len(byNumber[n]) == 0 {
			unavailable = append(unavailable, ch)
		}
		byNumber[n] = append(byNumber[n], ch)
	}
	unavailable = slices.DeleteFunc(unavailable, func(ch mangadata.Chapter) bool {
		return slices.ContainsFunc(byNumber[ch.Info().Number], func(ch mangadata.Chapter) bool { return ch.Info().Unavailable == "" })
	})
	slices.SortStableFunc(unavailable, func(a, b mangadata.Chapter) int { return cmp.Compare(a.Info().Number, b.Info().Number) })
	repeated := volumes.Repeated(chapters)
	apart := volumes.Apart(req.ByVolume, chapters)
	plan.ByVolume = apart
	if len(unavailable) == 0 && len(repeated) == 0 {
		return plan, nil
	}

	plan.options = DownloadOptions(false)
	plan.Format = plan.options.Format.String()
	plan.options.Directory, plan.options.CreateProviderDir = c.env.Root(), c.env.ProviderDirs()
	if plan.fill, err = client.NewFill(ctx, hc, manga, chapters[0], libmangal.ProviderInfo{}, plan.options); err != nil {
		return FillPlan{}, err
	}
	plan.Folder = plan.fill.Folder
	downloads, err := c.folderDownloads(plan.fill)
	if err != nil {
		return FillPlan{}, err
	}
	// a volume's chapter is unavailable when none at its volume and number can be downloaded
	can := map[selector.Position]bool{}
	for _, ch := range chapters {
		if ch.Info().Unavailable == "" {
			can[selector.PositionOf(ch)] = true
		}
	}
	extras := volumes.Extras(chapters, downloads, func(ch mangadata.Chapter) bool { return !can[selector.PositionOf(ch)] }, unavailable)
	titles := library.ChapterTitles(chapters)
	// titlesOf are the chapters whose titles are ch's: its volume's when its number restarts
	titlesOf := func(ch mangadata.Chapter) []mangadata.Chapter {
		p := selector.PositionOf(ch)
		return slices.DeleteFunc(slices.Clone(byNumber[p.Number]), func(o mangadata.Chapter) bool {
			return apart && repeated[p.Number] != nil && o.Volume().Info().Number != p.Volume
		})
	}
	for _, ch := range extras {
		n := ch.Info().Number
		plan.Extra = append(plan.Extra, FillChapter{Number: n, Title: library.ChapterTitles(titlesOf(ch))[n], Volume: ch.Volume().Info().Number})
	}
	number := func(a, b mangadata.Chapter) int { return cmp.Compare(a.Info().Number, b.Info().Number) }
	if apart {
		unavailable = append(unavailable, extras...)
		slices.SortStableFunc(unavailable, number)
	}
	if len(unavailable) == 0 {
		return plan, nil
	}
	if req.Chapters != "" {
		if unavailable, err = selector.Chapters(req.Chapters, unavailable); err != nil {
			return FillPlan{}, invalid("chapters: %s", err)
		}
	}
	downloaded := map[float32]bool{}
	for _, d := range downloads {
		downloaded[d.Chapter] = true
	}
	var todo []mangadata.Chapter
	for _, ch := range unavailable {
		n := ch.Info().Number
		if downloaded[n] && !(apart && slices.Contains(extras, ch)) {
			plan.Downloaded = append(plan.Downloaded, FillChapter{Number: n, Title: titles[n]})
			continue
		}
		todo = append(todo, ch)
	}
	if len(todo) == 0 {
		return plan, nil
	}

	from := req.From
	from.Query = cmp.Or(from.Query, plan.Manga.Title)
	report(ctx, library.Progress{Message: "finding the manga on " + from.Provider})
	fc, fromManga, fromChapters, releaseFrom, err := c.env.ProviderChapters(ctx, from.Provider, from.MangaID, from.Query, from.Selector)
	if err != nil {
		return FillPlan{}, err
	}
	// the job holds the provider's client while it runs
	releaseFrom()
	plan.Listed = lists.got
	plan.From, plan.FromManga, plan.fill.From = fc.Info(), fromManga.Info(), fc.Info()
	available := map[float32]mangadata.Chapter{}
	for _, ch := range fromChapters {
		info := ch.Info()
		if _, ok := available[info.Number]; !ok && info.Unavailable == "" {
			available[info.Number] = ch
		}
	}
	for _, ch := range todo {
		n := ch.Info().Number
		src, ok := available[n]
		byVolume := apart && repeated[n] != nil && ch.Volume().Info().Number != 0
		if byVolume {
			// the number alone could be another volume's chapter
			src = chapterAt(fromChapters, selector.PositionOf(ch), true)
			ok = src != nil
		}
		titles, same := titles, titlesOf(ch)
		if byVolume {
			titles = library.ChapterTitles(same)
		}
		if !ok {
			missing := FillChapter{Number: n, Title: titles[n]}
			if byVolume {
				missing.Volume = ch.Volume().Info().Number
			}
			plan.NotFound = append(plan.NotFound, missing)
			continue
		}
		info := src.Info()
		// the manga's title, else src's when it says more than the number
		title := library.ChapterTitles(append(same, src))[n]
		if req.FromTitles != nil {
			title = cmp.Or(titles[n], info.Title)
			if slices.Contains(req.FromTitles, n) {
				title = cmp.Or(info.Title, titles[n])
			}
		}
		plan.Found = append(plan.Found, FillChapter{Number: n, Title: title, OwnTitle: titles[n], FromTitle: info.Title, FromPlain: library.OnlyNumber(info.Title, n), URL: info.URL, Volume: ch.Volume().Info().Number})
		filled := plan.fill.Chapter(src, title, ch.Volume().Info())
		if byVolume {
			filled = client.ByVolume(filled)
		}
		plan.chapters = append(plan.chapters, filled)
	}
	return plan, nil
}

// folderDownloads are the downloads of the fill's folder.
func (c *Core) folderDownloads(fill client.Fill) ([]storage.Download, error) {
	parent, dir := fill.Folder, ""
	if fill.MangaDir {
		parent, dir = filepath.Dir(fill.Folder), filepath.Base(fill.Folder)
	}
	lib := c.env.Storage.Library()
	m, ok, err := lib.MangaByFolder(parent, dir)
	if err != nil || !ok {
		return nil, err
	}
	return lib.Downloads(m.ID)
}

// providerChapters finds the provider's manga (selector.Find) with its client, held until
// release, and lists its chapters as the site has them now (a download job's must be current;
// the list is kept for client.ListedChapters), or as withLists takes them.
func providerChapters(ctx context.Context, provider, id, query, sel string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
	cl, release, err := holdFiltered(ctx, provider)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	manga, err := selector.Find(ctx, client.Searcher(cl), id, query, sel)
	var chapters []mangadata.Chapter
	if err == nil {
		chapters, err = listFor(ctx, cl, manga)
	}
	if err != nil {
		release()
		return nil, nil, nil, nil, err
	}
	return cl, manga, chapters, release, nil
}

// lists is how a plan lists chapters: the kept lists first with cached, except the fresh
// providers'; got are the ones it got.
type lists struct {
	cached bool
	fresh  []string
	got    []client.Listing
}

type listsKey struct{}

func withLists(ctx context.Context, cached bool, fresh []string) (context.Context, *lists) {
	l := &lists{cached: cached, fresh: fresh}
	return context.WithValue(ctx, listsKey{}, l), l
}

func (l *lists) add(got client.Listing) {
	if l != nil {
		l.got = append(l.got, got)
	}
}

func listFor(ctx context.Context, cl *libmangal.Client, manga mangadata.Manga) ([]mangadata.Chapter, error) {
	l, _ := ctx.Value(listsKey{}).(*lists)
	if l != nil && l.cached && !slices.Contains(l.fresh, cl.Info().ID) {
		if chapters, listing, ok := client.KeptChapters(ctx, cl, manga); ok {
			l.add(listing)
			return chapters, nil
		}
	}
	chapters, err := client.MangaChapters(libmangal.Fresh(ctx), cl, manga)
	if err == nil {
		l.add(client.ListingOf(cl, manga.Info().ID, time.Now()))
	}
	return chapters, err
}

type filterKey struct{}

// withFilter makes providerChapters list with the request's own filters (a client of
// their own), not the shared client's.
func withFilter(ctx context.Context, f *ProviderFilter) context.Context {
	return context.WithValue(ctx, filterKey{}, f)
}

// holdFiltered is the provider's shared client, or one of its own with ctx's filters.
func holdFiltered(ctx context.Context, provider string) (*libmangal.Client, func(), error) {
	f, _ := ctx.Value(filterKey{}).(*ProviderFilter)
	if f == nil {
		cl, _, release, err := client.HoldByID(ctx, provider)
		return cl, release, err
	}
	cl, _, err := client.Filtered(ctx, provider, f.apply)
	if err != nil {
		return nil, nil, err
	}
	return cl, func() {
		if err := cl.Close(); err != nil {
			log.Warn("close %s: %s", cl, err)
		}
	}, nil
}
