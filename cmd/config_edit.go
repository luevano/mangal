package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/charmbracelet/x/editor"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

func init() {
	configCmd.AddCommand(configEditCmd)
}

var configEditCmd = &cobra.Command{
	Use:   "edit",
	Short: "Edit the config file in your editor",
	Long: `Open this machine's config file in $EDITOR (nano if it isn't set, notepad on Windows).
A missing file is written first, with every key as a commented default ("mangal config
write"). After the editor closes the file is read again and checked: a mistake is reported
with the key it's in, the file is left as you saved it. The settings stored in the database
(server settings, "mangal config info" shows where each key lives) aren't in the file:
"mangal config set" changes those.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if _, err := os.Stat(config.Path); os.IsNotExist(err) {
			if err := config.Write(); err != nil {
				return err
			}
		}
		if err := runEditor(cmd.Context(), config.Path); err != nil {
			return err
		}
		if err := config.Load(config.Path); err != nil {
			return fmt.Errorf("%s: %w (mangal config edit to fix it)", config.Path, err)
		}
		if err := config.Validate(); err != nil {
			return fmt.Errorf("%w (mangal config edit to fix it)", err)
		}
		// a key in the file that isn't read from it would look saved but do nothing
		for _, m := range config.MovedInFile() {
			cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": i18n.T("cli.config.moved_in_file", map[string]string{"key": m.Key, "new": m.NewKey})}))
		}
		for _, key := range config.Unsupported() {
			w := i18n.T("cli.config.ignored", map[string]string{"key": key})
			if sug := config.Suggest(key); sug != "" {
				w = i18n.T("cli.config.ignored_suggest", map[string]string{"key": key, "suggestion": strconv.Quote(sug)})
			}
			cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": w}))
		}
		successf(cmd, "%s", i18n.T("cli.config.valid", map[string]string{"path": config.Path}))
		return nil
	},
}

// runEditor opens path in the user's editor ($EDITOR) and waits for it to close.
func runEditor(ctx context.Context, path string) error {
	c, err := editor.CommandContext(ctx, "mangal", path)
	if err != nil {
		return err
	}
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("edit %s with %s: %w", path, c.Path, err)
	}
	return nil
}
