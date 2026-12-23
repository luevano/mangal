package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/storage"
)

// TrackerReads is the state of a user's reads from the trackers.
type TrackerReads struct {
	// Auto is their read.from_trackers: the scheduled job syncs theirs.
	Auto bool `json:"auto"`
	// Off is true when the library manga asked about is left out.
	Off bool `json:"off,omitempty"`
	// JobOff is true with jobs.trackers.enabled off; Next is the job's next run, zero
	// without one.
	JobOff bool            `json:"job_off,omitempty"`
	Next   time.Time       `json:"next,omitzero"`
	Last   *TrackerReadRun `json:"last,omitempty"`
}

// TrackerReadRun is how a user's last sync went.
type TrackerReadRun struct {
	At     time.Time `json:"at"`
	Marked int       `json:"marked"`
	Error  string    `json:"error,omitempty"`
}

// TrackerReadOptions are a sync's.
type TrackerReadOptions struct {
	// Plan only says what it would mark.
	Plan bool `json:"plan,omitempty"`
}

// TrackerReadSync is what a sync marked read, or would.
type TrackerReadSync struct {
	Mangas []TrackerReadManga `json:"mangas"`
	Marked int                `json:"marked"`
	// Error is why some trackers couldn't be asked.
	Error string `json:"error,omitempty"`
}

// TrackerReadManga is a manga's chapters a sync marks read, up to Progress, the highest
// count of the Trackers that are ahead.
type TrackerReadManga struct {
	Manga    int64     `json:"manga"`
	Title    string    `json:"title"`
	Progress int       `json:"progress"`
	Trackers []string  `json:"trackers"`
	Chapters []float32 `json:"chapters"`
}

// listProgress is client.ListProgress, swapped in tests.
var listProgress = client.ListProgress

func (t *localTracking) readRuns() storage.KV {
	return storage.KV{DB: t.core.env.Storage.Cache, Table: storage.TableOther, Owner: storage.OwnerMangal + "/trackers"}
}

func (t *localTracking) Reads(ctx context.Context, manga int64) (TrackerReads, error) {
	var out TrackerReads
	st, user := t.core.env.Storage, HistoryUser(ctx)
	on, _, err := client.UserSettingOf(st, user, config.UserReadFromTrackers)
	if err != nil {
		return out, err
	}
	out.Auto = on == true
	if manga != 0 {
		off, err := st.TrackerReads(user).Off()
		if err != nil {
			return out, err
		}
		out.Off = off[manga]
	}
	var last TrackerReadRun
	if found, err := t.readRuns().Get(user, &last); err != nil {
		return out, err
	} else if found {
		out.Last = &last
	}
	job, err := t.core.Kinds(nil, KindsOptions{}).Get(ctx, jobs.KindTrackers)
	if err != nil {
		return out, err
	}
	out.JobOff = !job.Enabled
	if out.Auto {
		out.Next = job.Next
	}
	return out, nil
}

func (t *localTracking) SetReads(ctx context.Context, manga int64, off bool) (TrackerReads, error) {
	if _, err := t.core.manga(manga); err != nil {
		return TrackerReads{}, err
	}
	if err := t.core.env.Storage.TrackerReads(HistoryUser(ctx)).SetOff(manga, off); err != nil {
		return TrackerReads{}, err
	}
	return t.Reads(ctx, manga)
}

// trackerAhead is a tracker with more read of a manga than the read history.
type trackerAhead struct {
	entry    storage.TrackerRead
	progress int
	row      storage.Track
}

func (t *localTracking) SyncReads(ctx context.Context, opts TrackerReadOptions) (TrackerReadSync, error) {
	out := TrackerReadSync{Mangas: []TrackerReadManga{}}
	st, user := t.core.env.Storage, HistoryUser(ctx)
	reads := st.TrackerReads(user)
	off, err := reads.Off()
	if err != nil {
		return out, err
	}
	applied, err := reads.Applied()
	if err != nil {
		return out, err
	}
	rows, err := st.Tracking().Of(user).LibraryRows()
	if err != nil {
		return out, err
	}

	ahead := map[int64][]trackerAhead{}
	var errs []string
	for _, src := range client.TrackerSources {
		if !client.TrackerEnabled(user, src.Code) {
			continue
		}
		var mine []trackerAhead
		for _, r := range rows {
			// chapters typed in that the tracker doesn't have yet are what counts
			if r.Source != src.Code || off[r.Manga] || r.Pending&storage.PendingProgress != 0 {
				continue
			}
			id := r.ID
			if id == "" {
				if id, err = client.TrackerID(st.Bindings(), r.TrackKey, src.Code); err != nil {
					return out, err
				}
			}
			if id != "" {
				mine = append(mine, trackerAhead{entry: storage.TrackerRead{Manga: r.Manga, Source: src.Code, ID: id}, row: r})
			}
		}
		if len(mine) == 0 {
			continue
		}
		list, err := listProgress(ctx, user, src.Code)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %s", src.Name, err))
			continue
		}
		for _, a := range mine {
			n, err := strconv.Atoi(a.entry.ID)
			if err != nil {
				continue
			}
			if a.progress = list[n]; a.progress <= applied[a.entry] {
				continue
			}
			suggestion, err := st.History().Of(user).Suggestion(a.row.TrackKey)
			if err != nil {
				return out, err
			}
			if (Track{Remote: &TrackerEntry{Found: true, Progress: a.progress}, Suggestion: suggestion}).Ahead() > 0 {
				ahead[a.row.Manga] = append(ahead[a.row.Manga], a)
			} else if !opts.Plan {
				if err := reads.SetApplied(a.entry, a.progress); err != nil {
					return out, err
				}
			}
		}
	}

	var failed error
	for id, trackers := range ahead {
		if failed = ctx.Err(); failed != nil {
			break
		}
		m, err := t.markAhead(ctx, id, trackers, opts.Plan)
		if err != nil {
			failed = err
			break
		}
		if len(m.Chapters) > 0 {
			out.Marked += len(m.Chapters)
			out.Mangas = append(out.Mangas, m)
		}
	}
	slices.SortFunc(out.Mangas, func(a, b TrackerReadManga) int { return strings.Compare(a.Title, b.Title) })
	out.Error = strings.Join(errs, "; ")
	if opts.Plan || ctx.Err() != nil {
		return out, failed
	}
	run := TrackerReadRun{At: t.core.env.Now(), Marked: out.Marked, Error: out.Error}
	if failed != nil {
		run.Error = failed.Error()
	}
	return out, errors.Join(failed, t.readRuns().Set(user, run))
}

// markAhead marks the manga's chapters up to the highest of its trackers' counts
// (MarkTrackedReq's), and records the counts as applied. Without a chapter up to it in the
// library nothing is recorded: it's tried again.
func (t *localTracking) markAhead(ctx context.Context, id int64, trackers []trackerAhead, plan bool) (TrackerReadManga, error) {
	st, user := t.core.env.Storage, HistoryUser(ctx)
	out := TrackerReadManga{Manga: id}
	for _, a := range trackers {
		out.Progress = max(out.Progress, a.progress)
		out.Trackers = append(out.Trackers, client.TrackerKey(a.entry.Source))
	}
	m, err := t.core.manga(id)
	if err != nil {
		return out, err
	}
	out.Title = cmp.Or(m.Title, m.Dir)
	downloads, err := st.Library().Downloads(id)
	if err != nil {
		return out, err
	}
	if len(storage.ApartNumbers(downloads)) != 0 {
		// the count doesn't say of which volume (Track.NumbersRestart)
		return out, nil
	}
	have, err := st.History().Of(user).ReadSet(storage.TrackKey{Manga: id})
	if err != nil {
		return out, err
	}
	req := MarkTrackedReq(storage.TrackKey{Manga: id}, out.Progress)
	picked, err := PickDownloads(req.Chapters, downloads, have)
	if errors.Is(err, ErrInvalid) {
		// no chapter up to it
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, d := range picked {
		if _, ok := have.Get(d.Volume, d.Chapter); !ok {
			out.Chapters = append(out.Chapters, d.Chapter)
		}
	}
	slices.Sort(out.Chapters)
	out.Chapters = slices.Compact(out.Chapters)
	if plan {
		return out, nil
	}
	if len(out.Chapters) > 0 {
		if _, err := t.core.History.Mark(ctx, req); err != nil {
			return out, err
		}
	}
	for _, a := range trackers {
		if err := st.TrackerReads(user).SetApplied(a.entry, a.progress); err != nil {
			return out, err
		}
		// the row shows the tracker's count, nothing to send
		if a.row.Pending == 0 && a.progress > a.row.Progress {
			after := a.row
			after.Progress = a.progress
			if _, err := st.Tracking().Of(user).Sent(a.row, after); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}
