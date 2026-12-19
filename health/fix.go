package health

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/luevano/mangal/v5/i18n"
)

// FixResult is what a finding's fix would do (the plan), or did.
type FixResult struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	// Plan are the changes, one per line.
	Plan []string `json:"plan"`
	// Nothing is true when there's nothing to do any more.
	Nothing bool   `json:"nothing,omitempty"`
	Applied bool   `json:"applied"`
	Message string `json:"message,omitempty"`
	// PlanCodes are Plan as codes (an empty code where there's only the English), MessageCode
	// and MessageArgs the Message of a fix with nothing to do (an applied one's is English).
	PlanCodes   []i18n.Msg        `json:"plan_codes,omitempty"`
	MessageCode string            `json:"message_code,omitempty"`
	MessageArgs map[string]string `json:"message_args,omitempty"`
	// Snapshot is the database snapshot of an applied library change: undoing it reverts
	// it.
	Snapshot string `json:"snapshot,omitempty"`
	// Change is the kind of the library change the fix plans (core.Kind: link, rename,
	// merge, ...) and Detail its plan's detail (the backups fix: a list of link details),
	// for a UI to show it as that change's plan; Watch is a watch fix's watch.
	Change string          `json:"change,omitempty"`
	Detail json.RawMessage `json:"detail,omitempty"`
	Watch  *FixWatch       `json:"watch,omitempty"`
}

// FixWatch is the watch a resume, hold or watch fix changes (ID 0: one it adds), Mark the
// hold it gets ("" clears it) and Hold the one it has.
type FixWatch struct {
	ID       int64  `json:"id,omitempty"`
	Title    string `json:"title"`
	Provider string `json:"provider"`
	MangaID  string `json:"manga_id,omitempty"`
	Mark     string `json:"mark,omitempty"`
	Hold     string `json:"hold,omitempty"`
}

// NotFixableError is a finding without a fix to apply as a change (core.HealthFixReq):
// its steps fix it (a scan has no plan).
type NotFixableError struct {
	Kind  string
	Steps []Action
}

func (e *NotFixableError) Error() string {
	if e.Kind == "" {
		return "the finding has no fix to apply here, its steps fix it"
	}
	return fmt.Sprintf("a %s isn't applied here, the finding's steps fix it", e.Kind)
}

// ErrChoice is a choice missing or not one of the fix's.
var ErrChoice = errors.New("invalid choice")

// Find is the finding (or summary item) with the key.
func (r Report) Find(key string) (Finding, bool) {
	return findKey(r.Findings, key)
}

func findKey(findings []Finding, key string) (Finding, bool) {
	for _, f := range findings {
		if strings.EqualFold(f.Key, key) {
			return f, true
		}
		if item, ok := findKey(f.Items, key); ok {
			return item, true
		}
	}
	return Finding{}, false
}
