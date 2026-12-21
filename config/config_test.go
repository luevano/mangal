package config

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/spf13/pflag"
)

func TestMain(m *testing.M) {
	// the developer's MANGAL_* variables must not change the results
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "MANGAL_") {
			os.Unsetenv(name)
		}
	}
	os.Exit(m.Run())
}

// reset starts from the defaults, with the config file (absent) in a temp dir.
func reset(t *testing.T) {
	t.Helper()
	Reset()
	dir = t.TempDir()
	Path = filepath.Join(dir, filename)
	unsupported = nil
}

func writeConfig(t *testing.T, toml string) {
	t.Helper()
	if err := os.WriteFile(Path, []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readConfig(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(Path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDefaults(t *testing.T) {
	reset(t)
	if err := Validate(); err != nil {
		t.Fatal(err)
	}
	if got := Providers.Parallelism.Get(); got != 4 {
		t.Errorf("parallelism %d", got)
	}
	if got := Icons.Get(); got != icon.TypeASCII {
		t.Errorf("icons %s", got)
	}
}

func TestPathEntryExpandsHome(t *testing.T) {
	reset(t)
	if err := Download.Path.Set("~/manga"); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(xdg.Home, "manga")
	if got := Download.Path.Get(); got != want {
		t.Errorf("wanted %q, got %q", want, got)
	}
	// the raw value keeps the ~
	if got, _ := Get(Download.Path.Key); got != "~/manga" {
		t.Errorf("raw %v", got)
	}
}

func TestEnv(t *testing.T) {
	reset(t)
	t.Setenv("MANGAL_DOWNLOAD_MANGA_NAME_TEMPLATE", "{{ .Manga.Title }}")
	t.Setenv("MANGAL_PROVIDERS_PARALLELISM", "5")
	t.Setenv("MANGAL_DOWNLOAD_MODE_DIR_DECIMAL", "448")
	t.Setenv("MANGAL_READ_FORMAT", "cbz")
	t.Setenv("MANGAL_ICONS", "nerd")
	t.Setenv("MANGAL_TUI_SKIP_HOME", "false")
	t.Setenv("MANGAL_PROVIDERS_MIRRORS", `{"mango-x": "https://x.example/"}`)
	if err := Validate(); err != nil {
		t.Fatal(err)
	}
	if got := Download.Manga.NameTemplate.Get(); got != "{{ .Manga.Title }}" {
		t.Errorf("template %q", got)
	}
	if got := Providers.Parallelism.Get(); got != 5 {
		t.Errorf("parallelism %d", got)
	}
	if got := Download.ModeDir.Get(); got != 0o700 {
		t.Errorf("mode %o", got)
	}
	if got := Read.Format.Get(); got != libmangal.FormatCBZ {
		t.Errorf("format %s", got)
	}
	if got := Icons.Get(); got != icon.TypeNerd {
		t.Errorf("icons %s", got)
	}
	if TUI.SkipHome.Get() {
		t.Error("skip home")
	}
	if got := Providers.Mirrors.Get()["mango-x"]; got != "https://x.example/" {
		t.Errorf("mirror %q", got)
	}
}

func TestInvalidEnv(t *testing.T) {
	for name, value := range map[string]string{
		"MANGAL_READ_FORMAT":           "bad",
		"MANGAL_ICONS":                 "x",
		"MANGAL_PROVIDERS_PARALLELISM": "300",
		"MANGAL_TUI_SKIP_HOME":         "maybe",
		"MANGAL_CACHE_TTL":             "1 day",
		"MANGAL_PROVIDERS_MIRRORS":     "x",
	} {
		t.Run(name, func(t *testing.T) {
			reset(t)
			t.Setenv(name, value)
			err := Validate()
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// a bad value can't come out of Get, the default does
	reset(t)
	t.Setenv("MANGAL_PROVIDERS_PARALLELISM", "300")
	if got := Providers.Parallelism.Get(); got != 4 {
		t.Errorf("parallelism %d", got)
	}
}

func TestFlags(t *testing.T) {
	reset(t)
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.Uint8("parallelism", 0, "")
	fs.String("format", "", "")
	if err := BindPFlag(Providers.Parallelism.Key, fs.Lookup("parallelism")); err != nil {
		t.Fatal(err)
	}
	if err := BindPFlag(Download.Format.Key, fs.Lookup("format")); err != nil {
		t.Fatal(err)
	}
	if err := BindPFlag("nope", fs.Lookup("format")); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("unknown key: %v", err)
	}
	// not given, the config applies
	if got := Providers.Parallelism.Get(); got != 4 {
		t.Errorf("parallelism %d", got)
	}
	if err := fs.Parse([]string{"--parallelism", "7", "--format", "bad"}); err != nil {
		t.Fatal(err)
	}
	if got := Providers.Parallelism.Get(); got != 7 {
		t.Errorf("parallelism %d", got)
	}
	if err := Validate(); err == nil || !strings.Contains(err.Error(), Download.Format.Key) {
		t.Errorf("bad format flag: %v", err)
	}
}

func TestParse(t *testing.T) {
	reset(t)
	tests := []struct {
		key, value string
		want       any
	}{
		{"providers.parallelism", "20", int64(20)},
		{"download.mode_dir_decimal", "493", int64(493)},
		{"icons", "nerd", "nerd"},
		{"download.format", "cbz", "cbz"},
		{"download.image_format", "webp", "webp"},
		{"tui.skip_home", "false", false},
		{"download.path", "~/dl", "~/dl"},
	}
	for _, tt := range tests {
		got, err := Parse(tt.key, tt.value)
		if err != nil || got != tt.want {
			t.Errorf("Parse(%q, %q) = %v (%T), %v", tt.key, tt.value, got, got, err)
		}
	}
	for key, value := range map[string]string{
		"providers.parallelism":            "0",
		"download.format":                  "bad",
		"download.image_format":            "avif",
		"download.image_quality":           "0",
		"icons":                            "x",
		"notification.discord.webhook_url": "https://example.com",
		"download.path":                    "",
	} {
		if _, err := Parse(key, value); err == nil {
			t.Errorf("Parse(%q, %q): no error", key, value)
		}
	}
	if _, err := Parse("nope", "x"); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("unknown key: %v", err)
	}
	if _, err := Get("nope"); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("unknown key: %v", err)
	}
}

func TestLoad(t *testing.T) {
	reset(t)
	writeConfig(t, "icons = 'Nerd'\nold_key = 1\n[download]\nmode_db_decimal = 384\n[library]\npath = ''\n[providers.mirrors]\nmango-x = 'https://x.example/'\n")
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	if got := Icons.Get(); got != icon.TypeNerd {
		t.Errorf("icons %s", got)
	}
	if got := Unsupported(); len(got) != 1 || got[0] != "old_key" {
		t.Errorf("unsupported %q", got)
	}
	// config write drops the retired keys, keeps the rest
	if err := Write(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "mode_db") || strings.Contains(string(data), "[library]") || !strings.Contains(string(data), "old_key") {
		t.Errorf("written:\n%s", data)
	}

	reset(t)
	if err := Load(filepath.Join(dir, "missing.toml")); err == nil {
		t.Error("explicit missing file: no error")
	}
	reset(t)
	if err := Load(""); err != nil {
		t.Errorf("default missing file: %v", err)
	}
}

func TestWriteKeyOnlyWritesThatKey(t *testing.T) {
	reset(t)
	writeConfig(t, "[download.metadata]\nsearch = true\n")
	// as a flag would do
	if err := Download.Metadata.Search.Set(false); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MANGAL_DOWNLOAD_PATH", "/env/path")

	if err := WriteKey(Serve.TLSKey.Key, "/tls.key"); err != nil {
		t.Fatal(err)
	}
	if err := Read.Format.Write(libmangal.FormatCBZ); err != nil {
		t.Fatal(err)
	}

	file := readConfig(t)
	for _, want := range []string{"tls_key = '/tls.key'", "format = 'CBZ'", "search = true"} {
		if !strings.Contains(file, want) {
			t.Errorf("no %q in:\n%s", want, file)
		}
	}
	for _, unwanted := range []string{"tls_cert", "/env/path"} {
		if strings.Contains(file, unwanted) {
			t.Errorf("%q written:\n%s", unwanted, file)
		}
	}
	if got := Read.Format.Get(); got != libmangal.FormatCBZ {
		t.Errorf("format not set: %s", got)
	}
	if err := WriteKey(Providers.Parallelism.Key, "300"); err == nil {
		t.Error("invalid value written")
	}
}

func TestWriteKeyDoesNotCreateConfig(t *testing.T) {
	reset(t)
	if err := WriteKey(Icons.Key, "nerd"); !errors.Is(err, ErrNoFile) {
		t.Errorf("got %v, want ErrNoFile", err)
	}
	if _, err := os.Stat(Path); err == nil {
		t.Error("config file was created")
	}
}

func TestCreateFile(t *testing.T) {
	reset(t)
	Path = filepath.Join(dir, "sub", filename)
	if err := CreateFile(); err != nil {
		t.Fatal(err)
	}
	if err := WriteKey(Icons.Key, "nerd"); err != nil {
		t.Fatal(err)
	}
	if file := readConfig(t); strings.TrimSpace(file) != "icons = 'nerd'" {
		t.Errorf("file:\n%s", file)
	}
}

func TestFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix modes")
	}
	reset(t)
	Path = filepath.Join(dir, "sub", filename)
	if err := CreateFile(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(Path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("new file: %v %v", info.Mode(), err)
	}
	if info, err := os.Stat(filepath.Dir(Path)); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("new dir: %v %v", info.Mode(), err)
	}

	// an existing file keeps its mode, through a symlink too
	if err := os.Chmod(Path, 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.toml")
	if err := os.Symlink(Path, link); err != nil {
		t.Fatal(err)
	}
	target := Path
	Path = link
	if err := WriteKey(Icons.Key, "nerd"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("link replaced: %v", err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("kept mode: %v %v", info.Mode(), err)
	}
	if _, readable := ReadableByOthers(); !readable {
		t.Error("0640 isn't readable by others")
	}
	if err := Write(); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
	if file := readConfig(t); !strings.Contains(file, "icons = 'nerd'") {
		t.Errorf("file:\n%s", file)
	}
}

func TestMasked(t *testing.T) {
	if Masked(Notification.Discord.WebhookURL.Key, "s3cret") == "s3cret" || Masked(Notification.Discord.WebhookURL.Key, "") != "" || Masked(Icons.Key, "nerd") != "nerd" {
		t.Error("masked wrong")
	}
}

func TestWrite(t *testing.T) {
	reset(t)
	Path = filepath.Join(dir, "sub", filename)
	t.Setenv("MANGAL_SERVE_HOST", "env.host")
	if err := Write(); err != nil {
		t.Fatal(err)
	}
	file := readConfig(t)
	if strings.Contains(file, "env.host") {
		t.Errorf("env value written:\n%s", file)
	}
	if !strings.Contains(file, "port = 6977") {
		t.Errorf("defaults not written:\n%s", file)
	}
}

func TestMirrors(t *testing.T) {
	reset(t)
	m := useMem(t, map[string]string{"providers.mirrors": `{"mango-mangakakalot":"https://www.mangakakalove.com/"}`})
	if got := Providers.Mirrors.Get()["mango-mangakakalot"]; got != "https://www.mangakakalove.com/" {
		t.Fatalf("got %q", got)
	}

	if err := SetMirror("mango-manganato", "https://www.nelomanga.net/"); err != nil {
		t.Fatal(err)
	}
	if err := SetMirror("mango-mangakakalot", ""); err != nil {
		t.Fatal(err)
	}
	// stored as each provider's setting, the old table row gone
	want := map[string]string{"providers.mango-manganato.mirror": `"https://www.nelomanga.net/"`}
	if !maps.Equal(m.values, want) {
		t.Errorf("want only the manganato mirror: %v", m.values)
	}
	if got := Providers.Mirrors.Get(); len(got) != 1 || got["mango-manganato"] != "https://www.nelomanga.net/" {
		t.Errorf("the table: %v", got)
	}

	if err := Set(Providers.Mirrors.Key, map[string]any{"mango-x": "not a url"}); err == nil {
		t.Error("invalid mirror: no error")
	}
}

func TestDescriptions(t *testing.T) {
	for _, key := range Keys() {
		if d, _ := Description(key); d == "" {
			t.Errorf("%s has no description", key)
		}
	}
	if !IsSecret(Notification.Discord.WebhookURL.Key) || IsSecret(Download.Path.Key) {
		t.Error("secret keys")
	}
}

func TestKindsAndValues(t *testing.T) {
	for key, want := range map[string]Kind{
		Download.Metadata.Strict.Key: KindBool,
		Providers.Parallelism.Key:    KindInt,
		Providers.Mirrors.Key:        KindMap,
		Download.Path.Key:            KindString,
	} {
		if got := KindOf(key); got != want {
			t.Errorf("%s: kind %d, want %d", key, got, want)
		}
	}
	if got := Values(Icons.Key); len(got) != 2 {
		t.Errorf("icons values %v", got)
	}
	if got := Values(Download.Path.Key); got != nil {
		t.Errorf("path values %v", got)
	}
}

func TestFileValueIgnoresEnv(t *testing.T) {
	reset(t)
	writeConfig(t, "[serve]\ntls_cert = '/from/file'\n")
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envName(Serve.TLSCert.Key), "/from/env")
	if got, _ := Get(Serve.TLSCert.Key); got != "/from/env" {
		t.Fatalf("Get %v, the env should win", got)
	}
	if got, err := FileValue(Serve.TLSCert.Key); err != nil || got != "/from/file" {
		t.Errorf("FileValue %v, %v", got, err)
	}
	if got, err := FileValue(Read.Format.Key); err != nil || got != "PDF" {
		t.Errorf("default %v, %v", got, err)
	}
}

func TestWriteKeepsComments(t *testing.T) {
	reset(t)
	writeConfig(t, "# my settings\nicons = 'nerd' # nerd font\n\n[library]\npath = ''\n")
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	if err := Write(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(Path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{"# my settings\n", "icons = 'nerd' # nerd font\n", "# port = 6977"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "[library]") {
		t.Errorf("retired table left:\n%s", got)
	}
}

func TestConcurrentGetSet(t *testing.T) {
	reset(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			_ = Download.Metadata.Strict.Get()
			_, _ = Get(Download.Path.Key)
		}
	}()
	for i := range 200 {
		_ = Download.Metadata.Strict.Set(i%2 == 0)
	}
	<-done
}

func TestFormatAndLanguageValidation(t *testing.T) {
	reset(t)
	for key, values := range map[string]map[string]bool{
		TUI.Chapter.NumberFormat.Key:       {"[%06.1f]": true, "[%07.2f]": true, "%g": true, "[%d]": false, "[%s %s]": false, "[ch]": false},
		TUI.Chapter.VolumeNumberFormat.Key: {"[V.%s]": true, "%v": true, "[V]": false, "[V.%s %s]": false},
		Providers.Filter.Language.Key:      {"en": true, "es-la": true, "pt-br": true, "zh-hk": true, "fil": true, "": false, "EN": false, "english": false, "en_US": false},
	} {
		for value, ok := range values {
			if _, err := Parse(key, value); (err == nil) != ok {
				t.Errorf("%s = %q: %v", key, value, err)
			}
		}
	}
}

func TestSizeEntry(t *testing.T) {
	reset(t)
	if got := Log.MaxSize.Get(); got != 10_000_000 {
		t.Errorf("default %d", got)
	}
	writeConfig(t, "[log]\nmax_size = '512KiB'\nmax_total_size = 0\n")
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	if got := Log.MaxSize.Get(); got != 512<<10 {
		t.Errorf("max_size %d", got)
	}
	if got := Log.MaxTotalSize.Get(); got != 0 {
		t.Errorf("max_total_size %d", got)
	}
	if _, err := Parse(Log.MaxSize.Key, "lots"); err == nil {
		t.Error("parse lots: no error")
	}
	for n, want := range map[int64]string{0: "0", 1234: "1234", 10_000_000: "10MB", 3 << 20: "3MiB", 1 << 30: "1GiB"} {
		if got := formatSize(n); got != want {
			t.Errorf("formatSize(%d) = %q, want %q", n, got, want)
		}
		if back, err := parseSize(formatSize(n)); err != nil || back != n {
			t.Errorf("parseSize(formatSize(%d)) = %d, %v", n, back, err)
		}
	}
}

func TestMatchScore(t *testing.T) {
	reset(t)
	if got := Metadata.MatchScore.Get(); got != 0.85 {
		t.Errorf("default %v", got)
	}
	for _, v := range []string{"0", "1.5", "-0.2", "high"} {
		if _, err := Parse(Metadata.MatchScore.Key, v); err == nil {
			t.Errorf("parse %s: no error", v)
		}
	}
	if _, err := Parse(Metadata.MatchScore.Key, "0.7"); err != nil {
		t.Error(err)
	}
	if got := Applies(Metadata.MatchScore.Key); got != "now" {
		t.Errorf("applies %s", got)
	}
}

func TestConnectionNames(t *testing.T) {
	for _, name := range []string{"", "local", "Local", "a:b", "a/b", " nas"} {
		if ValidConnectionName(name) == nil {
			t.Errorf("%q is accepted", name)
		}
	}
	for _, name := range []string{"nas-2", "My NAS", "nas.home"} {
		if err := ValidConnectionName(name); err != nil {
			t.Error(err)
		}
	}
	if Side(Connection.Key) != SideClient || Side(Connections.Key) != SideClient || !IsRisky(Connection.Key) || !IsRisky(Connections.Key) {
		t.Error("the connection keys are the client's and hidden over HTTP")
	}
}

// Every database key is the server's: what's the client's is in its own mangal.toml.
func TestSidesAndStorage(t *testing.T) {
	sides := map[string]string{"read.format": SideClient, "read.download_on_read": SideClient, "tui.skip_home": SideClient,
		"log.rotate": SideBoth, "data.path": SideBoth, "cache.path": SideBoth, "auth.keyring": SideBoth,
		"download.format": SideServer, "serve.port": SideServer, "auth.user": SideServer, "providers.path": SideServer}
	for key, want := range sides {
		if got := Side(key); got != want {
			t.Errorf("%s: %s, want %s", key, got, want)
		}
	}
	for _, key := range Keys() {
		if Side(key) != SideServer && StoredIn(key) == StoredDB {
			t.Errorf("%s is %s but stored in the database", key, Side(key))
		}
	}
}

type readOnlyStore struct{ values map[string]string }

func (s readOnlyStore) All() (map[string]string, int64, error) { return s.values, 1, nil }
func (s readOnlyStore) Revision() (int64, error)               { return 1, nil }
func (s readOnlyStore) Set(string, *string, bool, string) error {
	return errors.New("read-only")
}
func (s readOnlyStore) Imported() (bool, error) { return true, nil }

// On a server a key it hides answers the default, not this machine's value; a both or client
// key stays this machine's; back on local it's all this machine's again.
func TestUseServer(t *testing.T) {
	reset(t)
	writeConfig(t, "icons = 'nerd'\n[serve]\ntls_cert = '/from/file'\n[log]\ncompress = true\n")
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	if err := UseServer(readOnlyStore{}, "nas"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = UseLocal(readOnlyStore{}) })
	if got, _ := Get(Serve.TLSCert.Key); got != "" {
		t.Errorf("hidden key %v", got)
	}
	if got, _ := Get(Log.Compress.Key); got != true {
		t.Errorf("both key %v", got)
	}
	if got, _ := Get(Icons.Key); got != "nerd" {
		t.Errorf("client key %v", got)
	}
	if err := WriteKey(Serve.TLSCert.Key, "/x"); err == nil {
		t.Error("a server's key is written")
	}
	if err := WriteKey(Log.Compress.Key, false); err != nil {
		t.Errorf("both key: %v", err)
	}
	if err := UseLocal(readOnlyStore{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Get(Serve.TLSCert.Key); got != "/from/file" {
		t.Errorf("back on local %v", got)
	}
}

func TestServeURL(t *testing.T) {
	for _, good := range []string{"", "https://mangal.example", "http://192.0.2.1:6977/mangal/"} {
		if _, err := Parse("serve.url", good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	for _, bad := range []string{"mangal.example", "ftp://mangal.example", "https://", "https://mangal.example/?a=1", "https://mangal.example/#x", "https://u:p@mangal.example", "/mangal"} {
		if _, err := Parse("serve.url", bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := Serve.URL.Set("https://mangal.example/ "); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Serve.URL.Set("") })
	if got := Serve.URL.Get(); got != "https://mangal.example" {
		t.Errorf("got %q", got)
	}
	if Startup("serve.url") || !Startup("serve.port") {
		t.Error("serve.url applies now, serve.port on restart")
	}
}

// TestCheckServeURL: a server redirect needs serve.url, which can't be cleared while one uses it.
func TestCheckServeURL(t *testing.T) {
	t.Cleanup(func() { _ = Serve.URL.Set(""); _ = Metadata.MyAnimeList.Redirect.Set("local") })
	if err := CheckServeURL("metadata.myanimelist.redirect", "server"); err == nil {
		t.Error("server without serve.url accepted")
	}
	if err := Serve.URL.Set("https://mangal.example"); err != nil {
		t.Fatal(err)
	}
	if err := CheckServeURL("metadata.myanimelist.redirect", "server"); err != nil {
		t.Error(err)
	}
	if err := CheckServeURL("serve.url", ""); err != nil {
		t.Errorf("no redirect uses it: %v", err)
	}
	if err := Metadata.MyAnimeList.Redirect.Set("server"); err != nil {
		t.Fatal(err)
	}
	if err := CheckServeURL("serve.url", ""); err == nil || !strings.Contains(err.Error(), "metadata.myanimelist.redirect") {
		t.Errorf("cleared while used: %v", err)
	}
	if err := CheckServeURL("serve.url", "https://other.example"); err != nil {
		t.Error(err)
	}
}

// the connections are [[connections]] tables, written in place; 5.29.2's table of names
// reads as connections with those nicknames and is replaced on the next write
func TestConnectionsTables(t *testing.T) {
	reset(t)
	writeConfig(t, "# mine\nicons = 'ascii' # plain\n\n[connections]\nnas = 'http://nas.lan:6977'\n\n[tui]\n# keep\nskip_home = true\n")
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	if got := Connections.Get(); !slices.Equal(got, []Conn{{Address: "http://nas.lan:6977", Name: "nas"}}) {
		t.Fatalf("5.29.2's: %+v", got)
	}
	conns := []Conn{{Address: "http://nas.lan:6977", Name: "nas", User: "david"}, {Address: "https://mangal.example.com"}}
	if err := Connections.Write(conns); err != nil {
		t.Fatal(err)
	}
	file := readConfig(t)
	for _, want := range []string{"# mine", "icons = 'ascii' # plain", "[[connections]]\naddress = 'http://nas.lan:6977'\nname = 'nas'\nuser = 'david'\n\n[[connections]]\naddress = 'https://mangal.example.com'\n", "# keep\nskip_home = true"} {
		if !strings.Contains(file, want) {
			t.Errorf("no %q in:\n%s", want, file)
		}
	}
	if strings.Contains(file, "\n[connections]") {
		t.Errorf("the old table stays:\n%s", file)
	}
	if err := Load(Path); err != nil {
		t.Fatal(err)
	}
	if got := Connections.Get(); !slices.Equal(got, conns) {
		t.Errorf("read back: %+v", got)
	}
	if err := Connections.Write([]Conn{}); err != nil {
		t.Fatal(err)
	}
	if file := readConfig(t); strings.Contains(file, "connections") || !strings.Contains(file, "skip_home = true") {
		t.Errorf("none left:\n%s", file)
	}
	if err := Write(); err != nil {
		t.Fatal(err)
	}
}

// the settings list in the order mangal declares them, not by name
func TestOrder(t *testing.T) {
	declared := []string{"download.path", "download.format", "download.skip_if_exists", "download.process.split", "serve.host", "serve.port"}
	for i := 1; i < len(declared); i++ {
		if a, b := Order(declared[i-1]), Order(declared[i]); a < 0 || a >= b {
			t.Errorf("Order(%s) = %d, Order(%s) = %d: want the declared order", declared[i-1], a, declared[i], b)
		}
	}
	if u := Order(UserSettings[0].Key); u <= Order("serve.port") {
		t.Errorf("a user setting's order %d isn't after mangal's keys", u)
	}
	if o := Order("no.such.key"); o != -1 {
		t.Errorf("an unknown key's order is %d, want -1", o)
	}
}
