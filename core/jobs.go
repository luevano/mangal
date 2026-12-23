package core

import (
	"context"
	"fmt"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/volumes"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// DownloadReq is a download to queue: the provider's manga (MangaID, else the search of
// Query, Selector picking among its results), its chapters (the Chapters selector, else
// ChapterRefs), for reading if Read. It's plain data
// a remote jobs service sends as is; Have is the local shortcut.
type DownloadReq struct {
	Provider string `json:"provider"`
	MangaID  string `json:"manga_id,omitempty"`
	Query    string `json:"query,omitempty"`
	Selector string `json:"selector,omitempty"`
	// Chapters is a chapter selector: all, last, 12, 10-20, 30-.
	Chapters    string       `json:"chapters,omitempty"`
	ChapterRefs []ChapterRef `json:"chapter_refs,omitempty"`
	// ByVolume keeps the chapters of a number that restarts each volume (under two in the
	// manga's list) apart in the library, each its own chapter; nil: when they do restart
	// (volumes.Restart).
	ByVolume *bool `json:"by_volume,omitempty"`
	// Read is a download for reading: in the read format and, without
	// read.download_on_read, in the temp directory.
	Read bool `json:"read,omitempty"`
	// Origin is who starts it: the TUI screen's window key, "api: user kid".
	Origin string `json:"origin,omitempty"`
	// AnilistID and PreferProviderMetadata choose the manga's metadata (inline's flags,
	// client.ChosenMetadata): it's kept, no search, no binding.
	AnilistID              int  `json:"anilist_id,omitempty"`
	PreferProviderMetadata bool `json:"prefer_provider_metadata,omitempty"`
	// Filter and SearchMetadata are this download's own provider filters and metadata
	// search (inline's flags), nil the settings'; they change nothing else.
	Filter         *ProviderFilter `json:"filter,omitempty"`
	SearchMetadata *bool           `json:"search_metadata,omitempty"`
	// Have are the client, manga and chapters a local frontend already has: the local jobs
	// download them as they are (the manga's metadata searched or bound already, not
	// searched again), a remote service goes by the fields above.
	Have *DownloadHave `json:"-"`
}

// DownloadHave are DownloadReq.Have.
type DownloadHave struct {
	Client   *libmangal.Client
	Manga    mangadata.Manga
	Chapters []mangadata.Chapter
}

// ProviderFilter are a request's own providers.filter.* values, nil ones the settings'.
type ProviderFilter struct {
	Language                *string `json:"language,omitempty"`
	NSFW                    *bool   `json:"nsfw,omitempty"`
	AvoidDuplicateChapters  *bool   `json:"avoid_duplicate_chapters,omitempty"`
	ShowUnavailableChapters *bool   `json:"show_unavailable_chapters,omitempty"`
	ShowRetiredChapters     *bool   `json:"show_retired_chapters,omitempty"`
}

// Check is an error for an invalid language.
func (f ProviderFilter) Check() error {
	if f.Language == nil {
		return nil
	}
	if _, err := config.Parse(config.Providers.Filter.Language.Key, *f.Language); err != nil {
		return invalid("filter: %s", err)
	}
	return nil
}

func (f ProviderFilter) apply(o *libmangal.FilterOptions) {
	set := func(dst *bool, v *bool) {
		if v != nil {
			*dst = *v
		}
	}
	if f.Language != nil {
		o.Language = *f.Language
	}
	set(&o.NSFW, f.NSFW)
	set(&o.AvoidDuplicateChapters, f.AvoidDuplicateChapters)
	set(&o.ShowUnavailableChapters, f.ShowUnavailableChapters)
	set(&o.ShowRetiredChapters, f.ShowRetiredChapters)
}

// ChapterRef is a chapter of a manga as the jobs know it (jobs.ChapterKey).
type ChapterRef struct {
	Number float32 `json:"number"`
	Title  string  `json:"title,omitempty"`
	URL    string  `json:"url,omitempty"`
	// Volume, when set, picks that volume's: two may have the number and title, without a url.
	Volume float32 `json:"volume,omitempty"`
}

// ChapterRefOf is the chapter's ref.
func ChapterRefOf(c mangadata.Chapter) ChapterRef {
	info := c.Info()
	return ChapterRef{Number: info.Number, Title: info.Title, URL: info.URL, Volume: selector.PositionOf(c).Volume}
}

func (r ChapterRef) key() string { return jobs.Key(r.URL, r.Number, r.Title) }

// JobEventKind is what happened to a job.
type JobEventKind string

const (
	JobAdded    JobEventKind = "added"
	JobFinished JobEventKind = "finished"
	// JobChanged is jobs progressing, without a job.
	JobChanged JobEventKind = "changed"
)

// JobEvent is a job added or finished, or jobs changing.
type JobEvent struct {
	Seq  uint64       `json:"seq"`
	Kind JobEventKind `json:"kind"`
	Job  Job          `json:"job,omitzero"`
}

// JobsOptions are the local jobs' options.
type JobsOptions struct {
	// Find finds a download's manga and chapters (Env.ProviderChapters), mangal's own
	// providers when nil.
	Find func(ctx context.Context, provider, id, query, sel string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error)
	// Finally runs once each download ends (the TUI's desktop notification).
	Finally func(ctx context.Context, j jobs.Job)
	// Library is for the new and unread chapter selectors, they're invalid when nil.
	Library Library
	// Core is the services PlanFill, Fill and Kinds go through, Default when nil.
	Core func() (*Core, error)
}

// NewJobs are the jobs of the process's manager m.
func NewJobs(m *jobs.Manager, opts JobsOptions) Jobs { return localJobs{m: m, opts: opts} }

func (l localJobs) Download(ctx context.Context, req DownloadReq) (Job, error) {
	spec, err := l.downloadSpec(ctx, req)
	if err != nil {
		return Job{}, err
	}
	spec.User = RequestUser(ctx)
	return JobOf(l.m.Add(spec)), nil
}

// downloadSpec is the job of the request: what serve's POST /downloads and the TUI's
// chapters screen queue.
func (l localJobs) downloadSpec(ctx context.Context, req DownloadReq) (jobs.Spec, error) {
	have := req.Have
	if have == nil {
		switch {
		case req.MangaID == "" && req.Query == "":
			return jobs.Spec{}, invalid("manga_id or query is needed")
		case req.Chapters == "" && len(req.ChapterRefs) == 0:
			return jobs.Spec{}, invalid("chapters: a chapter selector is needed (all, last, 12, 10-20, 30-)")
		}
	}
	options := DownloadOptions(req.Read)
	if req.SearchMetadata != nil {
		options.SearchMetadata = *req.SearchMetadata
	}
	chosen := false
	if have != nil {
		options.SearchMetadata = false
	} else {
		var err error
		if req.Filter != nil {
			if err := req.Filter.Check(); err != nil {
				return jobs.Spec{}, err
			}
			ctx = withFilter(ctx, req.Filter)
		}
		if have, err = l.resolve(ctx, req); err != nil {
			return jobs.Spec{}, err
		}
		if chosen, err = client.ChosenMetadata(ctx, have.Client, have.Manga, req.AnilistID, req.PreferProviderMetadata); err != nil {
			return jobs.Spec{}, err
		}
		// a bound manga gets its metadata now, a search would replace it
		if chosen {
			options.SearchMetadata = false
		} else if bound, err := client.ApplyBinding(ctx, have.Client, have.Manga); err != nil {
			log.Warn("binding of %q: %s", have.Manga, err)
		} else if bound {
			options.SearchMetadata = false
		}
	}
	title := fmt.Sprintf("%s: %s", have.Manga.Info().Title, chaptersTitle(have.Chapters))
	spec := jobs.DownloadSpec(have.Client, have.Manga, have.Chapters, options, title, req.Origin)
	spec.Read = req.Read
	if chosen {
		run := spec.Run
		spec.Run = func(ctx context.Context, p *jobs.Progress) error { return run(client.WithoutBinding(ctx), p) }
	}
	if options.Directory == path.Temp() {
		run := spec.Run
		spec.Run = func(ctx context.Context, p *jobs.Progress) error {
			if _, err := path.EnsureTemp(); err != nil {
				return err
			}
			return run(ctx, p)
		}
	}
	spec.Finally = l.opts.Finally
	return spec, nil
}

// resolve finds the request's manga and chapters.
func (l localJobs) resolve(ctx context.Context, req DownloadReq) (*DownloadHave, error) {
	find := l.opts.Find
	if find == nil {
		find = providerChapters
	}
	c, manga, all, release, err := find(ctx, req.Provider, req.MangaID, req.Query, req.Selector)
	if err != nil {
		return nil, err
	}
	// the job holds the provider's client itself while it runs
	defer release()
	var chapters []mangadata.Chapter
	if req.Chapters != "" {
		var lookup selector.Lookup
		if l.opts.Library != nil {
			lookup = KnownChapters(ctx, l.opts.Library, c.Info(), manga)
		}
		if chapters, err = selector.ChaptersWith(req.Chapters, all, lookup); err != nil {
			return nil, invalid("chapters: %s", err)
		}
		if len(chapters) == 0 {
			return nil, invalid("chapters: %q matches none", req.Chapters)
		}
	} else {
		type ref struct {
			key    string
			volume float32
		}
		keys := map[ref]bool{}
		for _, r := range req.ChapterRefs {
			keys[ref{r.key(), r.Volume}] = true
		}
		found := map[ref]bool{}
		for _, ch := range all {
			key := jobs.ChapterKey(ch)
			for _, k := range []ref{{key, selector.PositionOf(ch).Volume}, {key, 0}} {
				if keys[k] && !found[k] {
					found[k] = true
					chapters = append(chapters, ch)
					break
				}
			}
		}
		if len(found) != len(keys) {
			return nil, invalid("chapters: %d of the %d asked aren't listed by %s", len(keys)-len(found), len(keys), req.Provider)
		}
	}
	if volumes.Apart(req.ByVolume, all) {
		chapters = volumes.Mark(chapters, all)
	}
	return &DownloadHave{Client: c, Manga: manga, Chapters: chapters}, nil
}

// chaptersTitle is "chapter 3" or "chapters 1-5 (4)".
func chaptersTitle(chapters []mangadata.Chapter) string {
	first, last := chapters[0].Info().Number, chapters[len(chapters)-1].Info().Number
	if len(chapters) == 1 {
		return "chapter " + stringutil.FormatFloat32(first)
	}
	return fmt.Sprintf("chapters %s-%s (%d)", stringutil.FormatFloat32(first), stringutil.FormatFloat32(last), len(chapters))
}

func (l localJobs) MangaStatus(provider, mangaID string) (jobs.Status, bool) {
	return l.m.MangaStatus(provider, mangaID)
}

func (l localJobs) ChapterStatus(provider, mangaID string, chapter ChapterRef) (jobs.Status, bool) {
	return l.m.KeyStatus(provider, mangaID, chapter.key())
}

func (l localJobs) Subscribe(ctx context.Context, after uint64) (<-chan JobEvent, error) {
	ch := make(chan JobEvent, 16)
	go func() {
		defer close(ch)
		first := true
		for {
			changed := l.m.Changed()
			events, seq := l.m.Events(after)
			after = seq
			for _, e := range events {
				kind := JobAdded
				if e.Kind == jobs.EventFinished {
					kind = JobFinished
				}
				select {
				case ch <- JobEvent{Seq: e.Seq, Kind: kind, Job: JobOf(e.Job)}:
				case <-ctx.Done():
					return
				}
			}
			if len(events) == 0 && !first {
				select {
				case ch <- JobEvent{Seq: seq, Kind: JobChanged}:
				default:
				}
			}
			first = false
			select {
			case <-changed:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}
