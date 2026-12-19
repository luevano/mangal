package loader

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/go-rod/rod/lib/launcher"
	"github.com/luevano/libmangal"
	"github.com/luevano/luaprovider"
	mangorod "github.com/luevano/mangoprovider/scraper/headless/rod"
)

// browsersOfProcess: The user data dirs of the chromiums this process started.
func browsersOfProcess(t *testing.T) map[string]bool {
	t.Helper()
	parents := map[int]int{}
	cmdlines := map[int][]byte{}
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, stat := range stats {
		b, err := os.ReadFile(stat)
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...
		fields := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(stat)))
		parents[pid], _ = strconv.Atoi(fields[1])
		cmdlines[pid], _ = os.ReadFile(filepath.Join(filepath.Dir(stat), "cmdline"))
	}
	dirs := map[string]bool{}
	for pid, cmdline := range cmdlines {
		ours := false
		for p := parents[pid]; p > 1 && !ours; p = parents[p] {
			ours = p == os.Getpid()
		}
		if !ours {
			continue
		}
		for arg := range bytes.SplitSeq(cmdline, []byte{0}) {
			if dir, ok := strings.CutPrefix(string(arg), "--user-data-dir="); ok {
				dirs[dir] = true
			}
		}
	}
	return dirs
}

// a Lua provider's headless browser and mangoprovider's transports are one chromium
func TestOneHeadlessBrowser(t *testing.T) {
	if testing.Short() || runtime.GOOS != "linux" || launcher.NewBrowser().Validate() != nil {
		t.Skip("needs linux and rod's chromium already downloaded")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<p id="c">headless</p>`)
	}))
	defer site.Close()

	script := `
local sdk = require("sdk")
function SearchMangas(query)
	local page = sdk.headless.browser():page(query)
	local text = page:element("#c"):html()
	page:close()
	return {{id = "1", title = text, url = query}}
end
function MangaVolumes(manga) return {} end
function VolumeChapters(volume) return {} end
function ChapterPages(chapter) return {} end
`
	info := libmangal.ProviderInfo{ID: "test", Name: "Test", Version: "0.1.0"}
	l, err := luaprovider.NewLoader([]byte(script), info, LuaOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	p, err := l.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	mangas, err := p.SearchMangas(context.Background(), site.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := mangas[0].Info().Title; !strings.Contains(got, "headless") {
		t.Errorf("title %q", got)
	}

	tr := mangorod.NewTransport(mangorod.Options{}, nil)
	defer tr.Close()
	req, _ := http.NewRequest(http.MethodGet, site.URL, nil)
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if dirs := browsersOfProcess(t); len(dirs) != 1 {
		t.Errorf("%d chromiums, want 1: %v", len(dirs), dirs)
	}
	if err := p.Close(); err != nil {
		t.Error(err)
	}
	if err := tr.Close(); err != nil {
		t.Error(err)
	}
	if dirs := browsersOfProcess(t); len(dirs) != 0 {
		t.Errorf("chromiums left: %v", dirs)
	}
}
