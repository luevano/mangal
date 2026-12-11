package core

import (
	"time"

	"github.com/luevano/mangal/v5/storage"
)

// The API's check runs (MANGA-122 F9): core owns their JSON (storage.CheckRun).

// CheckRun is a watch check run on the API.
type CheckRun struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind"`
	Started     time.Time  `json:"started"`
	Finished    time.Time  `json:"finished,omitzero"`
	Watches     int        `json:"watches"`
	NewChapters int        `json:"new_chapters"`
	Errors      int        `json:"errors"`
	Results     []WatchRun `json:"results,omitempty"`
}

// WatchRun is the check of a watch in a CheckRun.
type WatchRun struct {
	ID          int64        `json:"id"`
	CheckRun    int64        `json:"check_run"`
	Watch       int64        `json:"watch"`
	Provider    string       `json:"provider"`
	MangaID     string       `json:"manga_id"`
	Title       string       `json:"title"`
	From        *float32     `json:"from,omitempty"`
	Status      string       `json:"status"`
	Error       string       `json:"error,omitempty"`
	Started     time.Time    `json:"started"`
	Finished    time.Time    `json:"finished"`
	Chapters    []RunChapter `json:"chapters,omitempty"`
	NewChapters int          `json:"new_chapters"`
	Skipped     []float32    `json:"skipped,omitempty"`
}

// RunChapter is a chapter a WatchRun downloaded.
type RunChapter struct {
	Number float32 `json:"number"`
	Title  string  `json:"title"`
	Volume float32 `json:"volume"`
	Path   string  `json:"path"`
	URL    string  `json:"url"`
}

// CheckRunOf is the run on the API.
func CheckRunOf(r storage.CheckRun) CheckRun {
	out := CheckRun{ID: r.ID, Kind: r.Kind, Started: r.Started, Finished: r.Finished, Watches: r.Watches, NewChapters: r.NewChapters, Errors: r.Errors}
	out.Results = convertSlice(r.Results, watchRunOf)
	return out
}

func watchRunOf(w storage.WatchRun) WatchRun {
	return WatchRun{
		ID: w.ID, CheckRun: w.CheckRun, Watch: w.Watch, Provider: w.Provider, MangaID: w.MangaID, Title: w.Title,
		From: w.From, Status: w.Status, Error: w.Error, Started: w.Started, Finished: w.Finished,
		Chapters:    convertSlice(w.Chapters, func(c storage.RunChapter) RunChapter { return RunChapter(c) }),
		NewChapters: w.NewChapters, Skipped: w.Skipped,
	}
}

// CheckRunsOf are the runs on the API, never nil.
func CheckRunsOf(rs []storage.CheckRun) []CheckRun {
	return append([]CheckRun{}, convertSlice(rs, CheckRunOf)...)
}

// Storage is the run as storage has it.
func (r CheckRun) Storage() storage.CheckRun {
	out := storage.CheckRun{ID: r.ID, Kind: r.Kind, Started: r.Started, Finished: r.Finished, Watches: r.Watches, NewChapters: r.NewChapters, Errors: r.Errors}
	out.Results = convertSlice(r.Results, WatchRun.storage)
	return out
}

func (w WatchRun) storage() storage.WatchRun {
	return storage.WatchRun{
		ID: w.ID, CheckRun: w.CheckRun, Watch: w.Watch, Provider: w.Provider, MangaID: w.MangaID, Title: w.Title,
		From: w.From, Status: w.Status, Error: w.Error, Started: w.Started, Finished: w.Finished,
		Chapters:    convertSlice(w.Chapters, func(c RunChapter) storage.RunChapter { return storage.RunChapter(c) }),
		NewChapters: w.NewChapters, Skipped: w.Skipped,
	}
}

// convertSlice maps s, nil for nil (omitempty and null stay as they were).
func convertSlice[A, B any](s []A, f func(A) B) []B {
	if s == nil {
		return nil
	}
	out := make([]B, len(s))
	for i, a := range s {
		out[i] = f(a)
	}
	return out
}
