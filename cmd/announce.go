package cmd

import (
	"os"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/util/proc"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// announced is the command line announceStart logged, empty when it didn't.
var announced struct {
	line    string
	started time.Time
}

// announceStart logs that the command started (log file and journal) when a mangal serve
// of the same data runs on this machine, so its operator sees what else touches its data.
// Only the command and its flags' names: values and arguments may be secrets.
func announceStart(cmd *cobra.Command) {
	if !serveRunsHere() {
		return
	}
	line := cmd.CommandPath()
	if !cmd.HasParent() {
		line += " (tui)"
	}
	cmd.Flags().Visit(func(f *pflag.Flag) { line += " --" + f.Name })
	announced.line, announced.started = line, time.Now()
	log.Journal(log.LevelInfo, "%s (pid %d): started", line, os.Getpid())
}

// announceEnd logs how the announced command ended.
func announceEnd(err error) {
	if announced.line == "" {
		return
	}
	took := time.Since(announced.started).Round(time.Second)
	if err != nil {
		msg, _, _ := strings.Cut(err.Error(), "\n")
		log.Journal(log.LevelWarn, "%s (pid %d): failed after %s: %s", announced.line, os.Getpid(), took, msg)
		return
	}
	log.Journal(log.LevelInfo, "%s (pid %d): done in %s", announced.line, os.Getpid(), took)
}

// serveRunsHere is true when the data database's mangal serve runs on this machine.
func serveRunsHere() bool {
	data := watch.DataDB()
	d, found, err := watch.ReadDiscovery(watch.DiscoveryPath(data))
	return err == nil && found && d.Data == data && proc.Alive(d.PID)
}
