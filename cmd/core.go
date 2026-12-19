package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/spf13/cobra"
)

// newCore is the app's services (core.Default). Swapped in tests.
var newCore = core.Default

// changeCtx is the command's ctx with the progress of changes and libmangal's statuses on
// the status line.
func changeCtx(cmd *cobra.Command, st *status) context.Context {
	return st.Context(ctxOf(cmd))
}

// ctxOf is the command's ctx, a background one when it's run without (tests).
func ctxOf(cmd *cobra.Command) context.Context {
	if ctx := cmd.Context(); ctx != nil {
		return ctx
	}
	return context.Background()
}

// applyOpts tell the status line while a change waits for the library's lock.
func applyOpts(st *status) core.ApplyOpts {
	return core.ApplyOpts{OnWait: func(b client.LibraryBusy) { st.Set(b.Message()) }}
}

// printLines prints the lines on stdout.
func printLines(cmd *cobra.Command, lines []string) {
	for _, line := range lines {
		cmd.Println(line)
	}
}

// printResultLines prints what an apply did: warnings on stderr.
func printResultLines(cmd *cobra.Command, lines []core.Line) {
	for _, l := range lines {
		if l.Warn {
			cmd.PrintErrln(l.Text)
		} else {
			cmd.Println(l.Text)
		}
	}
}

// parseMangaID is a library manga argument: its id, its reference (11/shingeki-no-kyojin)
// or its slug alone when unique (core.ResolveManga), looked up only for a slug.
func parseMangaID(cmd *cobra.Command, arg string) (int64, error) {
	id, _, _ := strings.Cut(arg, "/")
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n, nil
	}
	if strings.Contains(arg, "/") {
		return 0, fmt.Errorf("invalid manga id %q", arg)
	}
	svc, err := newServices(cmd)
	if err != nil {
		return 0, err
	}
	return core.ResolveManga(ctxOf(cmd), svc.Library, arg)
}
