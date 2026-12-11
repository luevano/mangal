package library

import (
	"context"

	"github.com/luevano/libmangal/progress"
)

// Progress is where a long library operation is (library code never prints):
// libmangal's progress.Status, Message the phase (e.g. "scanning library"), Item the
// current item (e.g. a manga title).
type Progress = progress.Status

// report reports p to the ctx (progress.Report).
func report(ctx context.Context, p Progress) { progress.Report(ctx, p) }
