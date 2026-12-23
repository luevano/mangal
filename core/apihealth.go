package core

import (
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// The API's health report (MANGA-122 F9): core owns its JSON (health.Report).

// HealthReport is a health check's findings on the API.
type HealthReport struct {
	Findings  []HealthFinding `json:"findings"`
	Counts    HealthCounts    `json:"counts"`
	Network   bool            `json:"network"`
	Errors    []string        `json:"errors,omitempty"`
	Dismissed int             `json:"dismissed,omitempty"`
	// NetworkChecked is when the network checks last ran (health.Report.NetworkChecked).
	NetworkChecked time.Time `json:"network_checked,omitzero"`
}

// HealthCounts are a HealthReport's findings by severity and category.
type HealthCounts struct {
	Info       int            `json:"info"`
	Warning    int            `json:"warning"`
	Error      int            `json:"error"`
	ByCategory map[string]int `json:"by_category"`
}

// HealthFinding is a finding on the API (health.Finding).
type HealthFinding struct {
	Check    string        `json:"check"`
	Category string        `json:"category"`
	Severity string        `json:"severity"`
	Subject  HealthSubject `json:"subject"`
	Message  string        `json:"message"`
	// MessageCode and MessageArgs are Message as a code of the wording dictionary.
	MessageCode    string            `json:"message_code,omitempty"`
	MessageArgs    map[string]string `json:"message_args,omitempty"`
	DismissedItems int               `json:"dismissed_items,omitempty"`
	Details        []string          `json:"details,omitempty"`
	// DetailCodes are Details as codes, in their order.
	DetailCodes []i18n.Msg      `json:"detail_codes,omitempty"`
	Fix         HealthFix       `json:"fix"`
	Items       []HealthFinding `json:"items,omitempty"`
	Part        string          `json:"part,omitempty"`
	Key         string          `json:"key"`
	Dismissed   bool            `json:"dismissed,omitempty"`
	Network     bool            `json:"network,omitempty"`
	// Refs are the library mangas it names (health.Finding.Refs).
	Refs []storage.MangaRef `json:"refs,omitempty"`
}

// HealthSubject is what a finding is about.
type HealthSubject struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id,omitempty"`
	Name string `json:"name"`
}

// HealthFix is how a finding is fixed: its steps, a note and the action applied here.
type HealthFix struct {
	Steps    []HealthAction    `json:"steps,omitempty"`
	Note     string            `json:"note,omitempty"`
	NoteCode string            `json:"note_code,omitempty"`
	NoteArgs map[string]string `json:"note_args,omitempty"`
	Action   *HealthAction     `json:"action,omitempty"`
}

// HealthAction is a step or the action of a fix (health.Action).
type HealthAction struct {
	Kind     string                     `json:"kind"`
	Manga    int64                      `json:"manga,omitempty"`
	Watch    int64                      `json:"watch,omitempty"`
	Source   metadata.IDCode            `json:"source,omitempty"`
	IDs      []string                   `json:"ids,omitempty"`
	Provider string                     `json:"provider,omitempty"`
	MangaID  string                     `json:"manga_id,omitempty"`
	Mangas   []int64                    `json:"mangas,omitempty"`
	Paths    []string                   `json:"paths,omitempty"`
	Links    map[metadata.IDCode]string `json:"links,omitempty"`
	Mark     string                     `json:"mark,omitempty"`
	Reason   string                     `json:"reason,omitempty"`
	Title    string                     `json:"title,omitempty"`
	Checks   []string                   `json:"checks,omitempty"`
	Key      string                     `json:"key,omitempty"`
	Value    string                     `json:"value,omitempty"`
	Gaps     bool                       `json:"gaps,omitempty"`
	Network  bool                       `json:"network,omitempty"`
}

// HealthReportOf is the report on the API.
func HealthReportOf(r health.Report) HealthReport {
	out := HealthReport{Findings: HealthFindingsOf(r.Findings), Network: r.Network, Errors: r.Errors, Dismissed: r.Dismissed, NetworkChecked: r.NetworkChecked,
		Counts: HealthCounts{Info: r.Counts.Info, Warning: r.Counts.Warning, Error: r.Counts.Error}}
	if r.Counts.ByCategory != nil {
		out.Counts.ByCategory = make(map[string]int, len(r.Counts.ByCategory))
		for c, n := range r.Counts.ByCategory {
			out.Counts.ByCategory[string(c)] = n
		}
	}
	return out
}

// HealthFindingsOf are the findings on the API (nil for nil).
func HealthFindingsOf(fs []health.Finding) []HealthFinding { return convertSlice(fs, HealthFindingOf) }

// HealthFindingOf is the finding on the API.
func HealthFindingOf(f health.Finding) HealthFinding {
	out := HealthFinding{Check: f.Check, Category: string(f.Category), Severity: string(f.Severity), Subject: HealthSubject(f.Subject),
		Message: f.Message, MessageCode: f.MessageCode, MessageArgs: f.MessageArgs, DismissedItems: f.DismissedItems, Details: f.Details, DetailCodes: f.DetailCodes, Items: HealthFindingsOf(f.Items), Part: f.Part, Key: f.Key, Dismissed: f.Dismissed, Network: f.Network,
		Refs: f.Refs, Fix: HealthFix{Note: f.Fix.Note, NoteCode: f.Fix.NoteCode, NoteArgs: f.Fix.NoteArgs, Steps: convertSlice(f.Fix.Steps, healthActionOf)}}
	if f.Fix.Action != nil {
		a := healthActionOf(*f.Fix.Action)
		out.Fix.Action = &a
	}
	return out
}

func healthActionOf(a health.Action) HealthAction {
	return HealthAction{Kind: a.Kind, Manga: a.Manga, Watch: a.Watch, Source: a.Source, IDs: a.IDs, Provider: a.Provider, MangaID: a.MangaID,
		Mangas: a.Mangas, Paths: a.Paths, Links: a.Links, Mark: a.Mark, Reason: a.Reason, Title: a.Title, Checks: a.Checks, Key: a.Key,
		Value: a.Value, Gaps: a.Gaps, Network: a.Network}
}

// Health is the report as the health checks have it.
func (r HealthReport) Health() health.Report {
	out := health.Report{Findings: HealthFindings(r.Findings), Network: r.Network, Errors: r.Errors, Dismissed: r.Dismissed, NetworkChecked: r.NetworkChecked,
		Counts: health.Counts{Info: r.Counts.Info, Warning: r.Counts.Warning, Error: r.Counts.Error}}
	if r.Counts.ByCategory != nil {
		out.Counts.ByCategory = make(map[health.Category]int, len(r.Counts.ByCategory))
		for c, n := range r.Counts.ByCategory {
			out.Counts.ByCategory[health.Category(c)] = n
		}
	}
	return out
}

// HealthFindings are the API's findings as the health checks have them (nil for nil).
func HealthFindings(fs []HealthFinding) []health.Finding {
	return convertSlice(fs, func(f HealthFinding) health.Finding { return f.Health() })
}

// Health is the finding as the health checks have it.
func (f HealthFinding) Health() health.Finding {
	out := health.Finding{Check: f.Check, Category: health.Category(f.Category), Severity: health.Severity(f.Severity), Subject: health.Subject(f.Subject),
		Message: f.Message, MessageCode: f.MessageCode, MessageArgs: f.MessageArgs, DismissedItems: f.DismissedItems, Details: f.Details, DetailCodes: f.DetailCodes, Items: HealthFindings(f.Items), Part: f.Part, Key: f.Key, Dismissed: f.Dismissed, Network: f.Network,
		Refs: f.Refs, Fix: health.Fix{Note: f.Fix.Note, NoteCode: f.Fix.NoteCode, NoteArgs: f.Fix.NoteArgs, Steps: convertSlice(f.Fix.Steps, HealthAction.health)}}
	if f.Fix.Action != nil {
		a := f.Fix.Action.health()
		out.Fix.Action = &a
	}
	return out
}

func (a HealthAction) health() health.Action {
	return health.Action{Kind: a.Kind, Manga: a.Manga, Watch: a.Watch, Source: a.Source, IDs: a.IDs, Provider: a.Provider, MangaID: a.MangaID,
		Mangas: a.Mangas, Paths: a.Paths, Links: library.Links(a.Links), Mark: a.Mark, Reason: a.Reason, Title: a.Title, Checks: a.Checks, Key: a.Key,
		Value: a.Value, Gaps: a.Gaps, Network: a.Network}
}
