package watch

import (
	"fmt"

	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// FormatNumber is a chapter number, "-" for none.
func FormatNumber(n *float32) string {
	if n == nil {
		return "-"
	}
	return stringutil.FormatFloat32(*n)
}

// ChapterNumbers are the chapters' numbers as 65, 66, 67.5.
func ChapterNumbers(chapters []storage.RunChapter) string {
	ns := make([]float32, len(chapters))
	for i, ch := range chapters {
		ns[i] = ch.Number
	}
	return FormatNumbers(ns)
}

// Outcome is what a check of a watch did, the end of its line (Describe).
func Outcome(r Result, dryRun bool) string {
	n := len(r.Chapters)
	var outcome string
	switch {
	case r.Status == storage.StatusSkipped:
		return "skipped (" + r.Error + ")"
	case n == 0 && r.Error != "":
		return "ERROR " + r.Error
	case n == 0:
		outcome = "no new chapters"
	case dryRun:
		outcome = fmt.Sprintf("would download %d (%s)", n, ChapterNumbers(r.Chapters))
	case r.From != nil && *r.Newest() < *r.From:
		// only gaps below the last one
		outcome = fmt.Sprintf("downloaded %d (%s → %s)", n, FormatNumber(r.Lowest()), FormatNumber(r.Newest()))
	default:
		outcome = fmt.Sprintf("downloaded %d (%s → %s)", n, FormatNumber(r.From), FormatNumber(r.Newest()))
	}
	if r.Unavailable > 0 {
		outcome += fmt.Sprintf(", %d unavailable", r.Unavailable)
	}
	if len(r.Skipped) > 0 {
		outcome += ", skipped " + FormatNumbers(r.Skipped) + " (skip list)"
	}
	if r.Coverage != "" {
		outcome += "; another provider? " + r.Coverage + HeldBack(r.HeldBack)
	}
	if r.Error != "" {
		outcome += ", ERROR " + r.Error
	}
	return outcome
}
