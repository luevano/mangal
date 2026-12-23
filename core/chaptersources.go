package core

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// Why a provider can't give some of the chapters (ChapterSource.Reason).
const (
	SourceUnchecked   = "unchecked"
	SourceDisabled    = "disabled"
	SourceError       = "error"
	SourceUnavailable = "unavailable"
	SourceNotListed   = "not_listed"
	// SourceOtherLanguage: the site only has them in other languages than the provider's.
	SourceOtherLanguage = "other_language"
)

// ChapterSources are the providers missing chapters can come from.
type ChapterSources struct {
	// Sources are the manga's provider first, then its other linked ones, then the site its
	// volumes are looked up on.
	Sources []ChapterSource `json:"sources"`
}

// ChapterSource is a provider's manga and what it has of the asked chapters.
type ChapterSource struct {
	Provider string `json:"provider"`
	MangaID  string `json:"manga_id"`
	// Current is the manga's provider: its chapters download as its own.
	Current bool `json:"current,omitempty"`
	// Default is the one to get them from: the current one when it has them all (or isn't
	// checked yet), else the one with the most, the volumes' site first.
	Default bool `json:"default,omitempty"`
	Checked bool `json:"checked,omitempty"`
	// Have are the asked chapters it can give, of Asked.
	Have  []VolumeChapterRef `json:"have"`
	Asked int                `json:"asked"`
	// Reason is why it lacks some (SourceUnchecked, ...), Error the site's words for it.
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`

	// volumes is the site the manga's volumes are looked up on
	volumes bool
}

// pickChapter is the list's chapter for the ref, nil for none that downloads; why it's
// unavailable when it's only listed.
func pickChapter(chapters []mangadata.Chapter, ref VolumeChapterRef) (mangadata.Chapter, string) {
	if ch := chapterAt(chapters, selector.Position{Volume: ref.Apart, Number: ref.Number}, ref.Apart != 0); ch != nil {
		return ch, ""
	}
	for _, ch := range chapters {
		if info := ch.Info(); info.Number == ref.Number && info.Unavailable != "" {
			return nil, info.Unavailable
		}
	}
	return nil, ""
}

// fill sets what the source has of the chapters, by its list; other are those its site only
// has in other languages.
func (s *ChapterSource) fill(refs []VolumeChapterRef, list []mangadata.Chapter, other map[VolumeChapterRef]bool) {
	s.Checked = true
	for _, ref := range refs {
		ch, why := pickChapter(list, ref)
		switch {
		case ch != nil:
			s.Have = append(s.Have, ref)
		case why != "":
			s.Reason, s.Error = SourceUnavailable, why
		case other[ref] && s.Reason != SourceUnavailable:
			s.Reason = SourceOtherLanguage
		case s.Reason == "":
			s.Reason = SourceNotListed
		}
	}
}

// defaultSource marks the source to get the chapters from.
func defaultSource(sources []ChapterSource) {
	best := -1
	for i, s := range sources {
		if s.Current && (len(s.Have) == s.Asked || s.Reason == SourceUnchecked) {
			best = i
			break
		}
		if best < 0 || len(s.Have) > len(sources[best].Have) || s.volumes && len(s.Have) == len(sources[best].Have) {
			best = i
		}
	}
	if best >= 0 {
		sources[best].Default = true
	}
}

// chapterCandidates are the manga's providers' mangas and the site its volumes are looked up
// on, when that provider is enabled.
func (c *Core) chapterCandidates(m storage.Manga) ([]ChapterSource, error) {
	var out []ChapterSource
	add := func(provider, id string, current bool) {
		if !slices.ContainsFunc(out, func(s ChapterSource) bool { return s.Provider == provider }) {
			out = append(out, ChapterSource{Provider: provider, MangaID: id, Current: current, Have: []VolumeChapterRef{}})
		}
	}
	if src, ok := currentSource(m); ok && src.Gone.IsZero() {
		add(src.Provider, src.MangaID, true)
	}
	for _, s := range ownSources(m) {
		add(s.Provider, s.ID, false)
	}
	own, err := c.layoutOf(m.ID)
	if err != nil {
		return nil, err
	}
	if own != nil && own.From.Provider != "" && !config.ProviderDisabled(own.From.Provider) {
		add(own.From.Provider, own.From.ID, false)
		for i := range out {
			out[i].volumes = out[i].Provider == own.From.Provider
		}
	}
	return out, nil
}

func (v localVolumes) ChapterSources(ctx context.Context, manga int64, chapters []VolumeChapterRef, check bool) (ChapterSources, error) {
	c := v.core
	out := ChapterSources{Sources: []ChapterSource{}}
	if len(chapters) == 0 {
		return out, invalid("give the chapters")
	}
	m, err := c.manga(manga)
	if err != nil {
		return out, err
	}
	sources, err := c.chapterCandidates(m)
	if err != nil {
		return out, err
	}
	tags, err := c.env.Storage.Library().ChapterVolumes(m.ID)
	if err != nil {
		return out, err
	}
	other := map[string]map[VolumeChapterRef]bool{}
	for _, t := range tags {
		if t.OtherLanguage {
			if other[t.Site] == nil {
				other[t.Site] = map[VolumeChapterRef]bool{}
			}
			other[t.Site][VolumeChapterRef{t.Number, t.Apart}] = true
		}
	}
	for i := range sources {
		s := &sources[i]
		s.Asked = len(chapters)
		if config.ProviderDisabled(s.Provider) {
			s.Reason = SourceDisabled
			continue
		}
		list, ok, err := c.sourceList(ctx, s.Provider, s.MangaID, check)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		switch {
		case err != nil:
			s.Checked, s.Reason, s.Error = true, SourceError, err.Error()
		case !ok:
			s.Reason = SourceUnchecked
		default:
			s.fill(chapters, list, other[s.Provider])
		}
	}
	defaultSource(sources)
	out.Sources = append(out.Sources, sources...)
	return out, nil
}

// sourceList is the manga's chapter list on the provider: the one kept, else with check the
// site's (one list request); false when there's none.
func (c *Core) sourceList(ctx context.Context, provider, id string, check bool) ([]mangadata.Chapter, bool, error) {
	cl, release, err := c.Providers.Hold(ctx, provider)
	if err != nil {
		return nil, false, err
	}
	list, _, ok := client.ListedChapters(cl, id)
	release()
	if ok || !check {
		return list, ok, nil
	}
	ctx, _ = withLists(ctx, true, nil)
	_, _, list, release, err = c.env.ProviderChapters(ctx, provider, id, "", "")
	if err != nil {
		return nil, false, err
	}
	release()
	return list, true, nil
}

// planMissing is PlanFill for chapters the library lacks (FillReq.Missing): From's, into the
// library manga's folder as its own, like its other fills.
func (c *Core) planMissing(ctx context.Context, req FillReq) (FillPlan, error) {
	lib := c.env.Storage.Library()
	m, ok, err := lib.MangaBySource(req.Provider, req.MangaID)
	if err != nil {
		return FillPlan{}, err
	}
	if !ok {
		return FillPlan{}, &NotFoundError{What: fmt.Sprintf("no library manga of %s %q", req.Provider, req.MangaID)}
	}
	if err := c.mangaFolder(m); err != nil {
		return FillPlan{}, err
	}
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		return FillPlan{}, err
	}
	ctx, lists := withLists(ctx, req.Cached, req.Fresh)
	hc, homeManga, homeChapters, release, err := c.env.ProviderChapters(ctx, req.Provider, req.MangaID, "", "")
	if err != nil {
		return FillPlan{}, err
	}
	release()
	from := req.From
	from.Query = cmp.Or(from.Query, m.Title)
	report(ctx, library.Progress{Message: "finding the manga on " + from.Provider})
	fc, fromManga, fromChapters, release, err := c.env.ProviderChapters(ctx, from.Provider, from.MangaID, from.Query, from.Selector)
	if err != nil {
		return FillPlan{}, err
	}
	// the job holds the provider's client while it runs
	release()

	plan := FillPlan{Provider: hc.Info(), Manga: homeManga.Info(), From: fc.Info(), FromManga: fromManga.Info(),
		Folder: m.Path(), Listed: lists.got, options: DownloadOptions(false)}
	plan.Format = plan.options.Format.String()
	plan.fill = client.Fill{Provider: hc.Info(), Manga: homeManga, From: fc.Info(), Folder: m.Path(), MangaDir: m.Dir != ""}
	tags := storage.NewVolumeTags(nil, downloads)
	for _, ref := range req.Missing {
		n := ref.Number
		if slices.ContainsFunc(downloads, func(d storage.Download) bool {
			return d.Gone.IsZero() && d.Chapter == n && (ref.Apart == 0 || tags.Apart(d) == ref.Apart || d.Volume == ref.Apart)
		}) {
			plan.Downloaded = append(plan.Downloaded, FillChapter{Number: n, Volume: ref.Apart})
			continue
		}
		src, _ := pickChapter(fromChapters, ref)
		if src == nil {
			plan.NotFound = append(plan.NotFound, FillChapter{Number: n, Volume: ref.Apart})
			continue
		}
		// the manga's own title and volume for it, when its provider lists it
		volume, same := src.Volume().Info(), []mangadata.Chapter{}
		for _, ch := range homeChapters {
			if ch.Info().Number == n && (ref.Apart == 0 || ch.Volume().Info().Number == ref.Apart) {
				same = append(same, ch)
			}
		}
		if len(same) != 0 {
			volume = same[0].Volume().Info()
		}
		if ref.Apart != 0 {
			volume.Number = ref.Apart
		}
		info, title := src.Info(), library.ChapterTitles(append(same, src))[n]
		filled := plan.fill.Chapter(src, title, volume)
		if ref.Apart != 0 {
			filled = client.ByVolume(filled)
		}
		plan.Found = append(plan.Found, FillChapter{Number: n, Title: title, FromTitle: info.Title, FromPlain: library.OnlyNumber(info.Title, n), URL: info.URL, Volume: volume.Number})
		plan.chapters = append(plan.chapters, filled)
	}
	return plan, nil
}
