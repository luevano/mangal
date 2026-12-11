package library

import (
	"context"

	"github.com/luevano/libmangal/progress"
)

// reporting is a ctx whose progress reports are appended to lines.
func reporting(lines *[]string) context.Context {
	return progress.WithReporter(context.Background(), func(p Progress) { *lines = append(*lines, p.String()) })
}
