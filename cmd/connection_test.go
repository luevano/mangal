package cmd

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/spf13/cobra"
)

// runnable are the commands that run, without cobra's own.
func runnable(c *cobra.Command) []*cobra.Command {
	var all []*cobra.Command
	if c.Runnable() && c.Name() != "help" && startup(c) != startupNone || c == versionCmd {
		all = append(all, c)
	}
	for _, sub := range c.Commands() {
		all = append(all, runnable(sub)...)
	}
	return all
}

// A new command says how it works with the connection, so none acts on this machine while
// the user is on a server.
func TestEveryCommandHasAClass(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range runnable(rootCmd) {
		key := commandKey(c)
		seen[key] = true
		_, classed := commandClass[key]
		_, refused := serverRefuses[key]
		if classed == refused {
			t.Errorf("%q needs to be in commandClass or serverRefuses, one of them", key)
		}
	}
	for _, key := range slices.Concat(slices.Sorted(maps.Keys(commandClass)), slices.Sorted(maps.Keys(serverRefuses))) {
		if !seen[key] {
			t.Errorf("%q is no command", key)
		}
	}
}

// resetConnection puts the connection keys back after the test.
func resetConnection(t *testing.T) {
	t.Cleanup(func() {
		_ = config.Set(config.Connection.Key, config.LocalConnection)
		_ = config.Set(config.Connections.Key, []config.Conn{})
	})
}

func onServer(t *testing.T) {
	t.Helper()
	resetConnection(t)
	if err := config.Set(config.Connections.Key, []config.Conn{{Address: "http://nas.lan:6977", Name: "nas"}}); err != nil {
		t.Fatal(err)
	}
	if err := config.Set(config.Connection.Key, "nas"); err != nil {
		t.Fatal(err)
	}
}

func TestRefusedOnAServer(t *testing.T) {
	onServer(t)
	for _, c := range []*cobra.Command{notifyWebhookCmd, providersAddCmd, providersRmCmd} {
		if _, err := checkConnection(c); err == nil || !strings.Contains(err.Error(), "--local") || !strings.Contains(err.Error(), "machine") {
			t.Errorf("%s: %v", c.Name(), err)
		}
	}
	if _, err := checkConnection(libraryRmCmd); err != nil {
		t.Errorf("library rm: %v", err)
	}
	if _, err := checkConnection(serveCmd); err != nil {
		t.Errorf("serve reads the connection: %v", err)
	}
	remoteArgs.Local = true
	t.Cleanup(func() { remoteArgs.Local = false })
	if _, err := checkConnection(notifyWebhookCmd); err != nil {
		t.Errorf("notify webhook --local: %v", err)
	}
}

// serve never reads the connection, a bad one neither.
func TestServeIgnoresTheConnection(t *testing.T) {
	resetConnection(t)
	if err := config.Set(config.Connection.Key, "typo"); err != nil {
		t.Fatal(err)
	}
	if _, err := checkConnection(serveCmd); err != nil {
		t.Error(err)
	}
	if err := config.Validate(); err != nil {
		t.Error(err)
	}
	if _, err := checkConnection(libraryLsCmd); err == nil {
		t.Error("a frontend gets past a connection that doesn't exist")
	}
	remoteArgs.Remote = "http://x.lan"
	t.Cleanup(func() { remoteArgs.Remote = "" })
	if _, err := checkConnection(serveCmd); err == nil {
		t.Error("serve takes --remote")
	}
}

func TestOverridingFlagRefusedOnAServer(t *testing.T) {
	onServer(t)
	c := &cobra.Command{Use: "x"}
	rootCmd.AddCommand(c)
	t.Cleanup(func() { rootCmd.RemoveCommand(c) })
	commandClass["x"] = connFollows
	t.Cleanup(func() { delete(commandClass, "x") })
	c.Flags().String("format", "", "")
	configKeyFlag(c.Flags(), "format", config.Download.Format.Key)
	if _, err := checkConnection(c); err != nil {
		t.Errorf("not given: %v", err)
	}
	if err := c.Flags().Set("format", "pdf"); err != nil {
		t.Fatal(err)
	}
	if _, err := checkConnection(c); err == nil || !strings.Contains(err.Error(), "download.format is nas's") {
		t.Errorf("given: %v", err)
	}
	remoteArgs.Local = true
	t.Cleanup(func() { remoteArgs.Local = false })
	if _, err := checkConnection(c); err != nil {
		t.Errorf("local: %v", err)
	}
}

// inline download sends the provider filter and metadata search flags with its request on a
// server, nothing else takes them there
func TestRequestFlagsOnAServer(t *testing.T) {
	onServer(t)
	_ = inlineDownloadCmd.InheritedFlags()
	_ = inlineJSONCmd.InheritedFlags()
	if err := inlineJSONCmd.Flags().Set("language", "es-la"); err != nil {
		t.Fatal(err)
	}
	if _, err := checkConnection(inlineJSONCmd); err == nil || !strings.Contains(err.Error(), "nas's setting") {
		t.Errorf("inline json: %v", err)
	}
	// the flag is shared: a Set on another command's flags needs it unchanged
	inlineJSONCmd.Flags().Lookup("language").Changed = false
	fs := inlineDownloadCmd.Flags()
	for name, v := range map[string]string{"language": "es-la", "show-unavailable-chapters": "true", "search-metadata": "false"} {
		f := fs.Lookup(name)
		def := f.DefValue
		if err := fs.Set(name, v); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Value.Set(def); f.Changed = false })
	}
	if _, err := checkConnection(inlineDownloadCmd); err != nil {
		t.Errorf("inline download: %v", err)
	}
	filter, search := requestFilter(inlineDownloadCmd)
	if filter == nil || filter.Language == nil || *filter.Language != "es-la" || filter.ShowUnavailableChapters == nil || !*filter.ShowUnavailableChapters ||
		filter.NSFW != nil || search == nil || *search {
		t.Errorf("filter %+v, search %v", filter, search)
	}
}

// add adds the server alone (by its address), login adds a login and uses it, ls shows the
// tree, use picks a login, rename gives it a nickname, logout and rm; each refuses what isn't
// there
func TestConnectionCommands(t *testing.T) {
	old := config.Path
	config.Path = filepath.Join(t.TempDir(), "mangal.toml")
	t.Cleanup(func() { config.Path = old })
	resetConnection(t)
	asked := fakeAPI(t, map[string]string{
		"POST /auth/device": `{"secret":"s3cret","token":{"name":"tui@box"}}`,
		"GET /auth/me":      `{"name":"tui@box","kind":"token","device":"box","owner":"david","scopes":["read","progress"],"admin":false,"hide_unavailable":false}`,
		"DELETE /me/token":  "",
	})
	url := remoteArgs.Remote
	remoteArgs.Remote = ""
	t.Cleanup(func() { connectionArgs.User, connectionArgs.Device, connectionArgs.Name = "", "", "" })
	runIn := func(c *cobra.Command, in string, args ...string) (string, error) {
		t.Helper()
		c.SetIn(strings.NewReader(in))
		t.Cleanup(func() { c.SetIn(nil) })
		return run(t, c, args...)
	}

	connectionArgs.User, connectionArgs.Device = "david", "box"
	if _, err := runIn(connectionLoginCmd, "pw\n", url); err == nil || !strings.Contains(err.Error(), "add it first: mangal connection add "+url) {
		t.Errorf("login before add: %v", err)
	}
	if out, err := run(t, connectionAddCmd, url); err != nil || !strings.Contains(out, "added "+url) {
		t.Fatalf("add: %q %v", out, err)
	}
	if _, err := run(t, connectionAddCmd, url); err == nil {
		t.Error("added twice")
	}
	if out, _ := run(t, connectionLsCmd); !strings.Contains(out, url+"\n  └─ not logged in") {
		t.Errorf("ls before a login: %q", out)
	}
	if out, err := runIn(connectionLoginCmd, "pw\n", url); err != nil || !strings.Contains(out, "logged in to "+url+" as david") {
		t.Fatalf("login: %q %v", out, err)
	}
	if !strings.Contains(strings.Join(*asked, "\n"), `"device":"box"`) {
		t.Errorf("not logged in as the device: %v", *asked)
	}
	if out, err := run(t, connectionLsCmd); err != nil || !strings.Contains(out, "local  this machine  in use\n"+url+"\n  └─ david  reader  tui@box  used\n") {
		t.Errorf("ls: %q %v", out, err)
	}
	connectionArgs.User = "kid"
	if _, err := run(t, connectionUseCmd, url); err == nil {
		t.Error("used a login that isn't there")
	}
	connectionArgs.User = "david"
	if out, err := run(t, connectionUseCmd, url); err != nil || !strings.Contains(out, "now on "+url+" as david") {
		t.Errorf("use: %q %v", out, err)
	}
	if out, err := run(t, connectionRenameCmd, url, "home"); err != nil || !strings.Contains(out, "renamed "+url+" to home") || config.Connection.Get() != "home" {
		t.Errorf("rename: %q %v %q", out, err, config.Connection.Get())
	}
	if out, _ := run(t, connectionLsCmd); !strings.Contains(out, "home  "+url+"  in use\n  └─ david") {
		t.Errorf("ls after the rename: %q", out)
	}
	if _, err := run(t, connectionRmCmd, "home"); err == nil {
		t.Error("removed the one in use")
	}
	if _, err := run(t, configSetCmd, config.Connection.Key, "local"); err == nil || !strings.Contains(err.Error(), "mangal connection use") {
		t.Errorf("config set connection: %v", err)
	}
	if _, err := run(t, connectionUseCmd, "local"); err != nil {
		t.Fatal(err)
	}
	connectionArgs.User = ""
	if out, err := run(t, connectionLogoutCmd, "home"); err != nil || !strings.Contains(out, "logged out david on home") {
		t.Errorf("logout: %q %v", out, err)
	}
	if _, err := run(t, connectionLogoutCmd, "home"); err == nil {
		t.Error("logged out twice")
	}
	if out, err := run(t, connectionRmCmd, "home"); err != nil || !strings.Contains(out, "removed home") {
		t.Errorf("rm: %q %v", out, err)
	}
	if len(config.Connections.Get()) != 0 {
		t.Errorf("still there: %v", config.Connections.Get())
	}
	connectionArgs.Name = "nas"
	if out, err := run(t, connectionAddCmd, url); err != nil || !strings.Contains(out, "added nas ("+url+")") {
		t.Errorf("add --name: %q %v", out, err)
	}
}
