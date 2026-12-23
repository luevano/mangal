package health

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Saved is what the network checks found last, kept between runs (core saves it): an
// offline run adds the findings that still hold (Options.Kept).
type Saved struct {
	// Checked is when every network check last ran, zero if only some of them ever did.
	Checked  time.Time `json:"checked,omitzero"`
	Findings []Finding `json:"findings"`
	// Errors are that run's (a site that didn't answer).
	Errors []string `json:"errors,omitempty"`
}

// With is s after the network run: its findings replace those of the checks it ran, of
// the sources it looked up for L11.
func (s Saved) With(run Report, opts Options, at time.Time) Saved {
	if len(opts.Only) == 0 && opts.Sources == nil {
		return Saved{Checked: at, Findings: run.network, Errors: run.Errors}
	}
	ran, err := selected(opts.Only, true)
	if err != nil {
		return s
	}
	out := Saved{Checked: s.Checked, Errors: s.Errors, Findings: slices.Clone(run.network)}
	for _, f := range s.Findings {
		again := slices.ContainsFunc(ran, func(c check) bool { return c.id == f.Check })
		if again && f.Check == "L11" && opts.Sources != nil {
			provider, id, _ := strings.Cut(f.Part, "/")
			again = opts.Sources(provider, id)
		}
		if !again {
			out.Findings = append(out.Findings, f)
		}
	}
	return out
}

// keepSourceFinds is an L14 summary without the mangas that have a source by now (sources
// are the current ones), false when none is left.
func keepSourceFinds(f Finding, sources map[int64]string) (Finding, bool) {
	if sources == nil {
		return f, false
	}
	linked := func(id int64) bool { return sources[id] != "" }
	items := slices.DeleteFunc(slices.Clone(f.Items), func(i Finding) bool { return linked(i.Subject.ID) })
	if len(items) == len(f.Items) || len(items) == 0 {
		return f, len(items) != 0
	}
	f.Items = items
	f.say(f.MessageCode, map[string]string{"n": strconv.Itoa(len(items))})
	if a := f.Fix.Action; a != nil {
		left := *a
		left.Mangas = slices.DeleteFunc(slices.Clone(a.Mangas), linked)
		f.Fix.Action = &left
	}
	return f, true
}
