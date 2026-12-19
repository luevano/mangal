package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// IDLookupReq gives the chapters without a provider manga id whose library manga (0:
// every one) has no source on their provider the id of the manga their site lists each
// chapter under (see lookupIDs), only the Providers' chapters when set. Only the
// database changes, so undoing it restores the snapshot.
type IDLookupReq struct {
	Manga     int64    `json:"manga,omitempty"`
	Providers []string `json:"providers,omitempty"`
}

func (IDLookupReq) Kind() Kind { return KindIDLookup }

func (c *Core) planIDLookup(manga int64, providers []string) (library.IDLookupPlan, error) {
	var mangas []storage.Manga
	if manga != 0 {
		m, err := c.manga(manga)
		if err != nil {
			return library.IDLookupPlan{}, err
		}
		mangas = []storage.Manga{m}
	} else {
		var err error
		if mangas, err = c.env.Storage.Library().Mangas(); err != nil {
			return library.IDLookupPlan{}, err
		}
	}
	return library.PlanIDLookup(c.env.Storage.Library(), mangas, providers)
}

// idFound is a chapter's manga id its site gave, "" when the site no longer has it.
type idFound struct{ path, provider, id string }

// countGone is how many of found have no id: chapters their site no longer has.
func countGone(found []idFound) int {
	n := 0
	for _, f := range found {
		if f.id == "" {
			n++
		}
	}
	return n
}

func (r IDLookupReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	plan, err := c.planIDLookup(r.Manga, r.Providers)
	if err != nil {
		return nil, err
	}
	// sites that can't be looked up are listed, never asked
	var lines []string
	can := plan.Providers[:0:0]
	all := plan.Summary()
	plan.Chapters = 0
	for i, pr := range plan.Providers {
		line := fmt.Sprintf("%s: %s in %s", pr.Provider, stringutil.Quantify(pr.Chapters, "chapter", "chapters"), stringutil.Quantify(pr.Mangas, "manga", "mangas"))
		if why := c.cantLookUp(ctx, pr.Provider); why != "" {
			all.Providers[i].CantLookUp = why
			lines = append(lines, line+" (can't be looked up: "+cantLookUpText(why)+")")
			continue
		}
		lines = append(lines, line)
		can = append(can, pr)
		plan.Chapters += pr.Chapters
	}
	plan.Providers = can
	all.Chapters = plan.Chapters
	// the detail lists the sites that can't be looked up too, with why
	p := Plan{Detail: IDLookupPlanOf(all), Lines: lines}
	if plan.Chapters == 0 {
		p.Nothing = true
		p.Lines = append(p.Lines, "no chapters a site can look up")
		return &prepared{plan: p, tables: libraryTables}, nil
	}
	p.Summary = fmt.Sprintf("look up the manga id of %s", stringutil.Quantify(plan.Chapters, "chapter", "chapters"))
	return &prepared{
		plan:   p,
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			// the sites first, outside the operation: it only holds the library while writing
			var found []idFound
			for _, pr := range plan.Providers {
				ids, line, warn := c.lookupIDs(ctx, pr)
				found = append(found, ids...)
				opts.line(res, line, warn)
				if ctx.Err() != nil {
					break
				}
			}
			missing := countGone(found)
			res.Detail = len(found) - missing
			if len(found) == 0 {
				return ctx.Err()
			}
			sum := Text{"journal.summary.id_lookup", map[string]string{"n": strconv.Itoa(len(found) - missing)}}
			if missing != 0 {
				sum = Text{"journal.summary.id_lookup_gone", map[string]string{"n": strconv.Itoa(len(found) - missing), "gone": strconv.Itoa(missing)}}
			}
			return c.journaledText(ctx, string(KindIDLookup), sum.String(), sum, res, func(library.Journal) error {
				lib := c.env.Storage.Library()
				for _, f := range found {
					var err error
					if f.id == "" {
						err = lib.SetOriginGone(f.path)
					} else {
						err = lib.SetOrigin(f.path, f.provider, f.id)
					}
					if err != nil {
						return err
					}
				}
				return nil
			})
		},
	}, nil
}

// cantLookUp is why the provider's chapters can't be looked up (library.Cant*, else the
// error loading it), "" when they can: an empty URL asks nothing of a site that can, and is
// unsupported where it can't.
func (c *Core) cantLookUp(ctx context.Context, provider string) string {
	cl, release, err := c.Providers.Hold(ctx, provider)
	if errors.Is(err, client.ErrProviderNotFound) {
		return library.CantNotInstalled
	}
	if err != nil {
		return err.Error()
	}
	defer release()
	if _, _, err := cl.MangaIDByChapterURLContext(ctx, ""); errors.Is(err, libmangal.ErrMangaIDByChapterURLUnsupported) {
		return library.CantUnsupported
	}
	return ""
}

// cantLookUpText is a cantLookUp reason for the plan's lines.
func cantLookUpText(why string) string {
	switch why {
	case library.CantNotInstalled:
		return "not installed"
	case library.CantUnsupported:
		return "the provider has no way to find a manga from one of its chapters' URLs"
	}
	return why
}

// lookupIDs gives the provider's chapters the id of the manga their site lists them
// under: all at once on sites that can (batchIDs), else library manga by library manga:
// the site's mangas named like it first, then the
// manga of one chapter still without one at a time, each site manga's whole chapter list
// giving its chapters at once (one request per chapter on sites that can't list them).
// The first error (a rate limit, the site down) stops it: what it found by then is kept.
func (c *Core) lookupIDs(ctx context.Context, pr library.ProviderIDs) ([]idFound, string, bool) {
	cl, release, err := c.Providers.Hold(ctx, pr.Provider)
	if err != nil {
		return nil, fmt.Sprintf("%s: skipped, %s", pr.Provider, err), true
	}
	defer release()
	ctx, requests := loader.CountRequests(ctx)
	line := func(found []idFound, err error) string {
		missing := countGone(found)
		return idsLine(pr, len(found)-missing, missing, requests.Load(), err)
	}
	if found, err := batchIDs(ctx, cl, pr); !errors.Is(err, libmangal.ErrMangaIDsByChapterURLsUnsupported) {
		return found, line(found, err), err != nil
	}
	l := &idLookup{cl: cl, lists: map[string]map[string]bool{}}
	var found []idFound
	done := 0
	for _, group := range byLibraryManga(pr.Items) {
		ids, err := l.group(ctx, group, func(ch library.IDLookupChapter) {
			done++
			report(ctx, library.Progress{Message: "looking up " + pr.Provider, Done: done, Total: len(pr.Items), Item: ch.Title})
		})
		for _, f := range ids {
			found = append(found, idFound{f.path, pr.Provider, f.id})
		}
		if errors.Is(err, libmangal.ErrMangaIDByChapterURLUnsupported) && len(found) == 0 {
			return nil, fmt.Sprintf("%s: skipped, the provider has no way to find a manga from one of its chapters' URLs", pr.Provider), false
		}
		if err != nil && !errors.Is(err, libmangal.ErrMangaIDByChapterURLUnsupported) {
			return found, line(found, err), true
		}
	}
	return found, line(found, nil), false
}

// idsLine is the provider's line in the result, err the one that stopped it.
func idsLine(pr library.ProviderIDs, found, missing int, requests int64, err error) string {
	n := stringutil.Quantify(int(requests), "request", "requests")
	if err != nil {
		return fmt.Sprintf("%s: stopped after %d of %d chapters (%d found, %s): %s", pr.Provider, found+missing, len(pr.Items), found, n, err)
	}
	line := fmt.Sprintf("%s: %s of %d got their manga id (%s", pr.Provider, stringutil.Quantify(found, "chapter", "chapters"), len(pr.Items), n)
	if missing != 0 {
		line += fmt.Sprintf(", %d not on the site any more", missing)
	}
	return line + ")"
}

// batchIDs looks up every chapter at once on sites that can (libmangal.MangaIDsByChapterURLsProvider):
// their manga ids, "" for those the site doesn't have; on error, only what it found by then.
func batchIDs(ctx context.Context, cl *libmangal.Client, pr library.ProviderIDs) ([]idFound, error) {
	urls := make([]string, len(pr.Items))
	for i, ch := range pr.Items {
		urls[i] = ch.ChapterURL
	}
	ids, err := cl.MangaIDsByChapterURLsContext(ctx, urls)
	var found []idFound
	for _, ch := range pr.Items {
		if id, ok := ids[ch.ChapterURL]; ok {
			found = append(found, idFound{ch.Path, pr.Provider, id})
		}
	}
	if err != nil {
		return found, err
	}
	for _, ch := range pr.Items {
		if _, ok := ids[ch.ChapterURL]; !ok {
			found = append(found, idFound{ch.Path, pr.Provider, ""})
		}
	}
	report(ctx, library.Progress{Message: "looking up " + pr.Provider, Done: len(pr.Items), Total: len(pr.Items)})
	return found, nil
}

// byLibraryManga is the chapters by their library manga, in their order.
func byLibraryManga(items []library.IDLookupChapter) [][]library.IDLookupChapter {
	var groups [][]library.IDLookupChapter
	index := map[int64]int{}
	for _, ch := range items {
		i, ok := index[ch.Manga]
		if !ok {
			i = len(groups)
			index[ch.Manga] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], ch)
	}
	return groups
}

// idLookup is a provider's lookup, what it learnt of the site shared by the library mangas.
type idLookup struct {
	cl *libmangal.Client
	// lists are the site mangas' chapter URLs (sameURL) asked so far, by manga id
	lists             map[string]map[string]bool
	noTitles, noLists bool
}

// goneProbes are the chapters of a library manga asked, none found, before the rest count as
// gone without a request each.
const goneProbes = 3

// pathID is a chapter's manga id.
type pathID struct{ path, id string }

// group looks up the chapters of a library manga, calling progress for each it's done
// with: their manga ids ("" for those the site doesn't have), and the error that stopped it.
func (l *idLookup) group(ctx context.Context, chapters []library.IDLookupChapter, progress func(library.IDLookupChapter)) ([]pathID, error) {
	var found []pathID
	pending := slices.Clone(chapters)
	// take gives the id to the pending chapters in list, or at chapterURL
	take := func(id string, list map[string]bool, chapterURL string) {
		pending = slices.DeleteFunc(pending, func(ch library.IDLookupChapter) bool {
			u := sameURL(ch.ChapterURL)
			if !list[u] && u != chapterURL {
				return false
			}
			progress(ch)
			found = append(found, pathID{ch.Path, id})
			return true
		})
	}

	if !l.noTitles {
		ids, err := l.cl.MangaIDsByTitleContext(ctx, chapters[0].Title)
		if errors.Is(err, libmangal.ErrMangaIDsByTitleUnsupported) {
			l.noTitles = true
		} else if err != nil {
			return found, err
		}
		for _, id := range ids {
			if len(pending) == 0 {
				break
			}
			list, err := l.list(ctx, id)
			if err != nil {
				return found, err
			}
			take(id, list, "")
		}
	}
	// the first, last and middle chapters asked in a row without an answer: the site has
	// none of them any more (a removed manga), the rest aren't asked one by one
	gone := 0
	for len(pending) > 0 {
		if gone == goneProbes {
			for _, ch := range pending {
				progress(ch)
				found = append(found, pathID{ch.Path, ""})
			}
			break
		}
		chapterURL := pending[[]int{0, len(pending) - 1, len(pending) / 2}[gone]].ChapterURL
		id, ok, err := l.cl.MangaIDByChapterURLContext(ctx, chapterURL)
		if err != nil {
			return found, err
		}
		if !ok {
			id = ""
		}
		take(id, nil, sameURL(chapterURL))
		if id == "" {
			gone++
			continue
		}
		gone = 0
		list, err := l.list(ctx, id)
		if err != nil {
			return found, err
		}
		take(id, list, "")
	}
	return found, nil
}

// list is the site manga's chapter URLs (sameURL), asked once; nil if the site can't list them.
func (l *idLookup) list(ctx context.Context, id string) (map[string]bool, error) {
	if list, ok := l.lists[id]; ok || l.noLists {
		return list, nil
	}
	urls, err := l.cl.ChapterURLsByMangaIDContext(ctx, id)
	if errors.Is(err, libmangal.ErrChapterURLsByMangaIDUnsupported) {
		l.noLists = true
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	list := make(map[string]bool, len(urls))
	for _, u := range urls {
		list[sameURL(u)] = true
	}
	l.lists[id] = list
	return list, nil
}

// sameURL is a chapter URL to compare: scheme and host lowercase, without "www." or a
// trailing slash.
func sameURL(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return s
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawPath = strings.TrimSuffix(u.RawPath, "/")
	return u.String()
}
