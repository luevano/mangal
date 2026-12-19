package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/spf13/cobra"
)

// configOf is the config the command works on: the connection's, unless key is one each
// machine keeps (config.Side, "" for none).
func configOf(cmd *cobra.Command, key string) (core.Config, bool, error) {
	rc, err := connectRemote(cmd)
	if err != nil || rc == nil || (key != "" && config.Side(key) == config.SideClient) {
		return core.NewConfig(), false, err
	}
	sayOn(cmd, rc)
	return rc.Services().Config, true, nil
}

func init() {
	rootCmd.AddCommand(configCmd)
}

var configCmd = &cobra.Command{
	Use:         "config",
	Short:       "Manage configuration",
	Args:        cobra.NoArgs,
	Annotations: map[string]string{startupAnnotation: startupConfig},
}

var configInfoArgs = struct {
	JSON  bool
	Short bool
}{}

func init() {
	configCmd.AddCommand(configInfoCmd)

	f := configInfoCmd.Flags()
	f.BoolVarP(&configInfoArgs.JSON, "json", "j", false, "JSON output")
	f.BoolVarP(&configInfoArgs.Short, "short", "s", false, "Only print 'key: value'")

	configInfoCmd.MarkFlagsMutuallyExclusive("json", "short")
}

var configInfoCmd = &cobra.Command{
	Use:   "info",
	Short: "Show configuration information",
	Long:  "Show every config key with its value, default and description; secrets are masked (config get prints them).",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		type configEntry struct {
			Value       any           `json:"value"`
			Default     any           `json:"default"`
			Description string        `json:"description"`
			Stored      string        `json:"stored"`
			Source      config.Source `json:"source"`
			Applies     string        `json:"applies"`
			Side        string        `json:"side"`
		}

		cfg, onServer, err := configOf(cmd, "")
		if err != nil {
			return err
		}
		entries, err := cfg.List(ctxOf(cmd))
		if err != nil {
			return err
		}
		if onServer {
			// a server's client keys are its machine's, these are this mangal's
			entries = append(core.ClientConfig(), slices.DeleteFunc(entries, func(e core.ConfigEntry) bool { return config.Side(e.Key) == config.SideClient })...)
		}
		keys := make([]string, len(entries))
		configEntries := map[string]configEntry{}
		for i, e := range entries {
			keys[i] = e.Key
			configEntries[e.Key] = configEntry{Value: e.Value, Default: e.Default, Description: e.Description, Stored: e.Stored, Source: e.Source, Applies: e.Applies, Side: e.Side}
		}

		if configInfoArgs.JSON {
			jsonEntries, err := json.Marshal(configEntries)
			if err != nil {
				return err
			}
			cmd.Println(string(jsonEntries))
			return nil
		}

		w := styledAdaptive(cmd.OutOrStderr())
		for _, key := range keys {
			entry := configEntries[key]
			if configInfoArgs.Short {
				fmt.Fprintf(w, "%s:%s\n",
					style.Normal.Viewport.Render(key),
					style.Normal.Secondary.Render(fmt.Sprintf("%v", entry.Value)),
				)
				continue
			}
			fmt.Fprintln(w, style.Bold.Accent.Render(key))
			fmt.Fprintf(w, "  %s %s\n",
				style.Normal.Viewport.Render("Description:"),
				style.Normal.Secondary.Render(entry.Description),
			)
			fmt.Fprintf(w, "  %s %s\n",
				style.Normal.Viewport.Render("Value:"),
				style.Normal.Secondary.Render(fmt.Sprintf("%v", entry.Value)),
			)
			fmt.Fprintf(w, "  %s %s\n",
				style.Normal.Viewport.Render("Default:"),
				style.Normal.Secondary.Render(fmt.Sprintf("%v", entry.Default)),
			)
			fmt.Fprintf(w, "  %s %s\n",
				style.Normal.Viewport.Render("Stored:"),
				style.Normal.Secondary.Render(storedText(entry.Stored)+", the value comes from "+sourceText(entry.Source)+", "+appliesText(entry.Applies)),
			)
			fmt.Fprintf(w, "  %s %s\n",
				style.Normal.Viewport.Render("Side:"),
				style.Normal.Secondary.Render(entry.Side),
			)
		}
		return nil
	},
}

func init() {
	configCmd.AddCommand(configWriteCmd)
}

var configWriteCmd = &cobra.Command{
	Use:   "write",
	Short: "Write configuration to disk",
	Long: `Write every config key kept in the config file to it: its values stay, the keys it doesn't
have are listed as commented defaults ("# key = value": still the default, they follow mangal's;
set one with "mangal config set" or uncomment it). Values from environment variables or flags
aren't written. The file is edited in place: its comments and order stay, retired keys are
dropped; the keys stored in the database now aren't added and their old entries are left
alone. "mangal config clean" drops the unknown and moved keys and comments out values that
are the default.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if err := config.Write(); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.config.wrote", map[string]string{"path": config.Path}))
		return nil
	},
}

var configCleanArgs = struct {
	Apply bool
}{}

func init() {
	configCmd.AddCommand(configCleanCmd)
	configCleanCmd.Flags().BoolVar(&configCleanArgs.Apply, "apply", false, "Change the config file, instead of only listing the changes")
}

var configCleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Drop stale keys from the config file",
	Long: `Drop the keys mangal doesn't know (removed ones, typos: the closest key is suggested), the
retired ones and the ones stored in the database now (once they were copied there) from the
config file, and comment out the values that are the default
("# key = value", so they follow mangal's default). The rest of the file stays as it is,
comments included; a copy is saved next to it first (mangal.toml.<time>.bak).

Only lists the changes unless --apply is set.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		stale, err := config.StaleKeys()
		if err != nil {
			return err
		}
		if stale.Empty() && len(stale.Moved) == 0 {
			successf(cmd, "%s", i18n.T("cli.config.clean_nothing", map[string]string{"path": config.Path}))
			return nil
		}
		apply := configCleanArgs.Apply
		// says the line, its "would" variant without --apply
		say := func(id, wouldID string, args map[string]string) {
			if !apply {
				id = wouldID
			}
			cmd.Println(i18n.Text(id, args))
		}
		for _, k := range stale.Unknown {
			args := map[string]string{"key": k.Key, "suggestion": strconv.Quote(k.Suggestion), "set": k.Suggestion}
			if k.Suggestion != "" {
				say("cli.config.drop_unknown_suggest", "cli.config.would_drop_unknown_suggest", args)
			} else {
				say("cli.config.drop_unknown", "cli.config.would_drop_unknown", args)
			}
		}
		for _, k := range stale.Retired {
			say("cli.config.drop_retired", "cli.config.would_drop_retired", map[string]string{"key": k.Key, "reason": k.Reason})
		}
		for _, k := range stale.Moved {
			args := map[string]string{"key": k.Key, "new": k.NewKey}
			switch {
			case stale.MovedKept && k.NewKey != k.Key:
				cmd.Println(i18n.T("cli.config.keep_moved_as", args))
			case stale.MovedKept:
				cmd.Println(i18n.T("cli.config.keep_moved", args))
			case k.NewKey != k.Key:
				say("cli.config.drop_moved_as", "cli.config.would_drop_moved_as", args)
			default:
				say("cli.config.drop_moved", "cli.config.would_drop_moved", args)
			}
		}
		if n := len(stale.Defaults); n > 0 {
			say("cli.config.comment_defaults", "cli.config.would_comment_defaults", map[string]string{"n": strconv.Itoa(n), "keys": strings.Join(stale.Defaults, ", ")})
		}
		if !configCleanArgs.Apply {
			cmd.Println(i18n.T("cli.config.apply_file", nil))
			return nil
		}
		backup, err := config.Clean(stale)
		if err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.config.cleaned", map[string]string{"path": config.Path, "backup": backup}))
		return nil
	},
}

func init() {
	configCmd.AddCommand(configGetCmd)
}

var configGetCmd = &cobra.Command{
	Use:               "get key",
	Short:             "Get config value by key",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completionConfigKeys,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, onServer, err := configOf(cmd, args[0])
		if err != nil {
			return err
		}
		if _, user := config.UserSettingOf(args[0]); onServer || user {
			e, err := cfg.Get(ctxOf(cmd), args[0])
			if err != nil {
				return err
			}
			cmd.Println(e.Value)
			return nil
		}
		if !config.Exists(args[0]) {
			// a provider's setting
			core.LoadProviderSettings()
		}
		value, err := config.Get(args[0])
		if err != nil {
			return err
		}
		cmd.Println(value)
		return nil
	},
}

func init() {
	configCmd.AddCommand(configSetCmd)
}

var configSetCmd = &cobra.Command{
	Use:   "set key value",
	Short: "Sets value to the config key",
	Long: `Set the value of the config key where it's stored: the config file (created if there's
none; only that key changes, the rest of the file, comments and order, stays as it is) or
the data database (the settings that are the same for every mangal using it, and the
providers' settings, providers.<id>.<key>). A user setting (read.history.*) is yours: it
changes only your user's (auth.user, or your login on a server).`,
	Args:              cobra.ExactArgs(2),
	ValidArgsFunction: completionConfigKeys,
	RunE: func(cmd *cobra.Command, args []string) error {
		key, value := args[0], args[1]
		cfg, onServer, err := configOf(cmd, key)
		if err != nil {
			return err
		}
		e, err := cfg.Set(ctxOf(cmd), key, value)
		switch {
		case err != nil && key == config.Connection.Key:
			return fmt.Errorf("%w: mangal connection use", err)
		case err != nil && key == config.Connections.Key:
			return fmt.Errorf("%w: mangal connection add, rename and rm", err)
		case errors.Is(err, config.ErrNoFile):
			return fmt.Errorf("%w (mangal config write)", err)
		case err != nil:
			return err
		}
		successf(cmd, "%s", i18n.T("cli.config.set", map[string]string{"key": strconv.Quote(key), "value": fmt.Sprint(config.Masked(key, value))}))
		if onServer {
			if e.Restart {
				cmd.PrintErrln(i18n.T("cli.notice", map[string]string{"text": i18n.T("cli.config.server_restart", map[string]string{"key": key})}))
			}
			return nil
		}
		if e.Source.Kind == "env" {
			cmd.PrintErrln(i18n.T("cli.notice", map[string]string{"text": i18n.T("cli.config.env_overrides", map[string]string{"env": e.Source.Name})}))
		}
		restartNotice(cmd, key)
		if mode, readable := config.ReadableByOthers(); readable && e.Secret && e.Stored == string(config.StoredFile) {
			cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": i18n.T("cli.config.readable", map[string]string{"path": config.Path, "mode": fmt.Sprintf("%o", mode)})}))
		}
		return nil
	},
}

// restartNotice says when the key is only read at start (a running serve or TUI keeps
// the old value).
func restartNotice(cmd *cobra.Command, key string) {
	if config.Applies(key) == "restart" {
		cmd.PrintErrln(i18n.T("cli.notice", map[string]string{"text": i18n.T("cli.config.restart", map[string]string{"key": key})}))
	}
}

func storedText(stored string) string {
	switch stored {
	case string(config.StoredDB):
		return "in the database (shared by every mangal using it)"
	case config.StoredUser:
		return "in the database, yours (each user has their own)"
	}
	return "in mangal.toml (this machine)"
}

func sourceText(src config.Source) string {
	switch src.Kind {
	case "flag":
		return "the flag " + src.Name
	case "env":
		return "the environment variable " + src.Name
	case "run":
		return "this run"
	case "file":
		return "mangal.toml"
	case "db":
		return "the database"
	case config.StoredUser:
		return "your setting"
	}
	return "the default"
}

func appliesText(applies string) string {
	switch applies {
	case "restart":
		return "a change applies when mangal restarts"
	case "reload":
		return "a change applies when the providers load again"
	}
	return "a change applies at once"
}

var configHistoryArgs = struct {
	Limit int
	JSON  bool
}{}

func init() {
	configCmd.AddCommand(configHistoryCmd)
	f := configHistoryCmd.Flags()
	f.IntVarP(&configHistoryArgs.Limit, "limit", "n", 50, "At most this many changes, 0 for all")
	f.BoolVarP(&configHistoryArgs.JSON, "json", "j", false, "JSON output")
}

var configHistoryCmd = &cobra.Command{
	Use:   "history [key]",
	Short: "List the changes of the settings stored in the database",
	Long: `List the changes of the settings stored in the database (every key, or the one given),
newest first: when, who, the key, the old and the new value (secrets masked, "default" when
unset). "mangal config undo <id>" sets a change's key back. The keys in mangal.toml have no
history.`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completionConfigKeys,
	RunE: func(cmd *cobra.Command, args []string) error {
		key := ""
		if len(args) == 1 {
			key = args[0]
		}
		cfg, _, err := configOf(cmd, "")
		if err != nil {
			return err
		}
		changes, err := cfg.History(ctxOf(cmd), key, configHistoryArgs.Limit)
		if err != nil {
			return err
		}
		if configHistoryArgs.JSON {
			data, err := json.Marshal(changes)
			if err != nil {
				return err
			}
			cmd.Println(string(data))
			return nil
		}
		if len(changes) == 0 {
			cmd.Println(i18n.T("cli.config.no_changes", nil))
			return nil
		}
		for _, c := range changes {
			cmd.Printf("%d  %s  %s  %s: %s -> %s\n", c.ID, display.Time(c.At).Format("2006-01-02 15:04"), c.Who, c.Key, changeValue(c.Old), changeValue(c.New))
		}
		return nil
	},
}

func changeValue(v *string) string {
	if v == nil {
		return "default"
	}
	return *v
}

func init() {
	configCmd.AddCommand(configUndoCmd)
}

var configUndoCmd = &cobra.Command{
	Use:   "undo id",
	Short: "Set a setting back to its value before a change",
	Long: `Set the key of the change (its id in "mangal config history") back to its old value. It's
recorded as a change of its own, so it can be undone too. Refused when the key changed after
it (undo the later change first) and for secrets (their history doesn't keep the value).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("%q isn't a change id", args[0])
		}
		cfg, _, err := configOf(cmd, "")
		if err != nil {
			return err
		}
		e, err := cfg.Undo(ctxOf(cmd), id)
		if err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.config.set_back", map[string]string{"key": strconv.Quote(e.Key), "value": fmt.Sprint(e.Value)}))
		restartNotice(cmd, e.Key)
		return nil
	},
}

var configExportArgs = struct {
	File string
}{}

func init() {
	configCmd.AddCommand(configExportCmd)
	configExportCmd.Flags().StringVarP(&configExportArgs.File, "file", "f", "", "Write to this file instead of the standard output")
}

var configExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Write the settings stored in the database as TOML",
	Long: `Write every setting stored in the database (the providers' too) with its value as TOML,
secrets left out: edit it and load it with "mangal config import". The keys in mangal.toml
aren't in it, the file itself is their copy.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		data, err := core.NewConfig().Export(ctxOf(cmd))
		if err != nil {
			return err
		}
		if configExportArgs.File == "" {
			_, err := cmd.OutOrStdout().Write(data)
			return err
		}
		if err := os.WriteFile(configExportArgs.File, data, 0o600); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.config.exported", map[string]string{"path": configExportArgs.File}))
		return nil
	},
}

var configImportArgs = struct {
	Apply bool
}{}

func init() {
	configCmd.AddCommand(configImportCmd)
	configImportCmd.Flags().BoolVar(&configImportArgs.Apply, "apply", false, "Change the settings, instead of only listing the changes")
}

var configImportCmd = &cobra.Command{
	Use:   "import file",
	Short: "Load settings into the database from a TOML file",
	Long: `Load the settings of a TOML file (as "mangal config export" writes it; keys left out stay
as they are) into the database. Lists what would change; --apply changes it, as one
operation that "mangal library undo" reverts. Keys of mangal.toml, unknown keys and invalid
values are errors, nothing changes then.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		cfg := core.NewConfig()
		changes, err := cfg.ImportPlan(ctxOf(cmd), data)
		if err != nil {
			return err
		}
		if len(changes) == 0 {
			successf(cmd, "%s", i18n.T("cli.config.import_nothing", map[string]string{"path": args[0]}))
			return nil
		}
		for _, c := range changes {
			args := map[string]string{"key": c.Key, "old": fmt.Sprint(config.Masked(c.Key, c.Old)), "new": fmt.Sprint(config.Masked(c.Key, c.New))}
			if configImportArgs.Apply {
				cmd.Println(i18n.T("cli.config.import_set", args))
			} else {
				cmd.Println(i18n.T("cli.config.import_would_set", args))
			}
		}
		if !configImportArgs.Apply {
			cmd.Println(i18n.T("cli.config.apply_settings", nil))
			return nil
		}
		id, err := cfg.Import(ctxOf(cmd), changes)
		if err != nil {
			return err
		}
		successf(cmd, "%s", i18n.N("cli.config.imported", len(changes), map[string]string{"op": strconv.FormatInt(int64(id), 10)}))
		for _, c := range changes {
			restartNotice(cmd, c.Key)
		}
		return nil
	},
}
