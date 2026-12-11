package cmd

import (
	"testing"

	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/cobra"
)

func TestBindFlags(t *testing.T) {
	cmd, args, err := rootCmd.Find([]string{"bind", "mango-mangapill", "mid:2", "--anilist", "30013", "--kitsu", "11", "--default", "kitsu", "--remove", "mal"})
	if err != nil || cmd != bindCmd {
		t.Fatalf("%v, %v", cmd, err)
	}
	if err := cmd.ParseFlags(args); err != nil {
		t.Fatal(err)
	}
	defer func() {
		bindArgs.Anilist, bindArgs.Kitsu, bindArgs.Primary, bindArgs.Remove = "", "", "", nil
		cmd.Flags().Lookup("default").Changed = false
	}()
	// --default is --primary's old name
	if bindArgs.Anilist != "30013" || bindArgs.Kitsu != "11" || bindArgs.Primary != "kitsu" || len(bindArgs.Remove) != 1 {
		t.Errorf("parsed %+v", bindArgs)
	}
	if c, _, err := rootCmd.Find([]string{"bind", "ls"}); err != nil || c != bindLsCmd {
		t.Errorf("bind ls: %v", err)
	}
}

func TestFormatBindings(t *testing.T) {
	got := formatBindings([]storage.Binding{{Source: "kt", ID: "11", Default: true}, {Source: "al", ID: "30013", Origin: storage.OriginAutomatic, Score: 0.724}, {Source: "ap", ID: "5"}})
	if want := "Kitsu 11 (default), AniList 30013 (backup) [a search's 72% match], ap 5 (backup)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// every --json is -j too
func TestJSONFlags(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if f := c.Flags().Lookup("json"); f != nil && f.Shorthand != "j" {
			t.Errorf("%s: --json without -j", c.CommandPath())
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(rootCmd)
	if f := inlineDownloadCmd.Flags().Lookup("json-output"); f == nil || !f.Hidden {
		t.Errorf("inline download --json-output: %+v", f)
	}
}

// manga ids and queries aren't completed with provider ids, nor files
func TestCompletion(t *testing.T) {
	noFileCompletion(rootCmd)
	for _, path := range [][]string{{"history"}, {"bind"}, {"watch", "add"}, {"library", "downloads"}} {
		c, _, err := rootCmd.Find(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, dir := c.ValidArgsFunction(c, []string{"mango-mangapill"}, ""); len(got) != 0 || dir != cobra.ShellCompDirectiveNoFileComp {
			t.Errorf("%v second arg: %v, %v", path, got, dir)
		}
	}
	c, _, _ := rootCmd.Find([]string{"watch", "rm"})
	if c.ValidArgsFunction == nil {
		t.Error("watch rm completes files")
	}
	if got, dir := completionConfigKeys(nil, []string{"icons"}, ""); len(got) != 0 || dir != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("config set value: %v, %v", got, dir)
	}
}
