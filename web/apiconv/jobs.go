package apiconv

import (
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Job is the job as the API answers it.
func Job(j core.Job) apiv1.Job {
	job := apiv1.Job{Id: j.ID, Kind: j.Kind.String(), Title: j.Title, Providers: orEmpty(j.Providers), Status: j.Status.String(),
		Added: j.Added, Started: optTime(j.Started), Finished: optTime(j.Finished), NoteAt: optTime(j.NoteAt)}
	if j.Read {
		job.Read = &j.Read
	}
	for _, f := range []struct {
		v string
		p **string
	}{{j.MangaID, &job.MangaId}, {j.Message, &job.Message}, {j.Note, &job.Note}, {j.Error, &job.Error}, {j.Origin, &job.Origin}} {
		if f.v != "" {
			v := f.v
			*f.p = &v
		}
	}
	if j.Total != 0 {
		job.Done, job.Total = &j.Done, &j.Total
	}
	if j.Part != 0 {
		job.Part = &j.Part
	}
	if j.Ahead != 0 {
		job.Ahead, job.Behind = &j.Ahead, &j.Behind
	}
	if len(j.Results) != 0 {
		results := make([]apiv1.JobResult, 0, len(j.Results))
		for _, r := range j.Results {
			jr := apiv1.JobResult{Chapter: r.Chapter, Title: r.Title}
			for _, f := range []struct {
				v string
				p **string
			}{{r.Path, &jr.Path}, {r.Status, &jr.Status}, {r.Skipped, &jr.Skipped}, {r.Unavailable, &jr.Unavailable}, {r.Error, &jr.Error}} {
				if f.v != "" {
					v := f.v
					*f.p = &v
				}
			}
			results = append(results, jr)
		}
		job.Results = &results
	}
	if len(j.Lines) != 0 {
		job.Lines = &j.Lines
	}
	return job
}

// JobOf is the API's job as core's.
func JobOf(j apiv1.Job) core.Job {
	out := core.Job{ID: j.Id, Title: j.Title, Providers: j.Providers, MangaID: deref(j.MangaId), Message: deref(j.Message),
		Note: deref(j.Note), NoteAt: deref(j.NoteAt), Origin: deref(j.Origin), Done: deref(j.Done), Total: deref(j.Total), Part: deref(j.Part), Error: deref(j.Error),
		Added: j.Added, Started: deref(j.Started), Finished: deref(j.Finished), Ahead: deref(j.Ahead), Behind: deref(j.Behind), Read: deref(j.Read), Lines: deref(j.Lines)}
	// an unknown kind or status (a newer server's) stays the zero one
	_ = out.Kind.UnmarshalText([]byte(j.Kind))
	_ = out.Status.UnmarshalText([]byte(j.Status))
	for _, r := range deref(j.Results) {
		out.Results = append(out.Results, core.JobResult{Chapter: r.Chapter, Title: r.Title, Path: deref(r.Path), Status: deref(r.Status),
			Skipped: deref(r.Skipped), Unavailable: deref(r.Unavailable), Error: deref(r.Error)})
	}
	return out
}
