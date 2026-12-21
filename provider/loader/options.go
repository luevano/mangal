package loader

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-rod/rod"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/luaprovider"
	sdk "github.com/luevano/luaprovider/lib"
	"github.com/luevano/luaprovider/lib/headless"
	luaoptions "github.com/luevano/luaprovider/lib/options"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/meta"
	"github.com/luevano/mangal/v5/util/netguard"
	"github.com/luevano/mangoplus"
	"github.com/luevano/mangoprovider/scraper/headless/flaresolverr"
	mangorod "github.com/luevano/mangoprovider/scraper/headless/rod"
)

// HTTPTimeout is the timeout of every HTTP request mangal and the providers make.
const HTTPTimeout = time.Minute

// HTTPClient is a new client with HTTPTimeout, its requests logged with --debug.
func HTTPClient() *http.Client {
	return &http.Client{Timeout: HTTPTimeout, Transport: DebugTransport(nil)}
}

// mangaDexUserAgent sends mangal's own User-Agent instead of a browser one to MangaDex, which
// answers spoofed ones with a challenge page (covers in the web UI and downloads, 2026-11).
type mangaDexUserAgent struct{ next http.RoundTripper }

func (t mangaDexUserAgent) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	if (host == "mangadex.org" || strings.HasSuffix(host, ".mangadex.org")) && strings.HasPrefix(req.Header.Get("User-Agent"), "Mozilla/") {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", meta.AppName+"/"+meta.Version)
	}
	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

// Guard is the private address guard from the config (providers.allow_private_addresses,
// providers.private_allowlist), the hosts of providers.mirrors allowed.
func Guard() *netguard.Guard {
	allow := slices.Clone(config.Providers.Private.Allowlist.Get())
	for _, mirror := range config.Providers.Mirrors.Get() {
		if u, err := url.Parse(mirror); err == nil && u.Hostname() != "" {
			allow = append(allow, u.Hostname())
		}
	}
	options := netguard.Options{AllowPrivate: config.Providers.Private.Allow.Get(), Allow: allow}
	guard, err := netguard.New(options)
	if err != nil {
		// the config validates the allowlist, so only the mirrors are left
		log.Error("private address guard: %s", err)
		options.Allow = nil
		guard, _ = netguard.New(options)
	}
	return guard
}

// ProviderHTTPClient is HTTPClient through Guard: the client of the providers and of what
// fetches their urls.
func ProviderHTTPClient() *http.Client {
	// outside the guard, which only guards the transports it knows
	client := Guard().Client(HTTPClient())
	client.Transport = countRequests{mangaDexUserAgent{client.Transport}}
	return client
}

type requestCountKey struct{}

// CountRequests is ctx counting the requests made with it through ProviderHTTPClient; the
// counts of ctx's own CountRequests go on.
func CountRequests(ctx context.Context) (context.Context, *atomic.Int64) {
	n := new(atomic.Int64)
	outer, _ := ctx.Value(requestCountKey{}).([]*atomic.Int64)
	return context.WithValue(ctx, requestCountKey{}, append(slices.Clip(outer), n)), n
}

type offlineKey struct{}

// ErrOffline is a request refused under Offline.
var ErrOffline = errors.New("cached answers only, not asking the site")

// Offline is ctx under which the providers answer from their caches only: a request through
// ProviderHTTPClient, FlareSolverr or a Lua provider's headless browser fails with ErrOffline.
// shortcut: mangoprovider's own headless browser (fetch.Headless, no provider uses it) isn't
// guarded, guard it in mangoprovider when one does.
func Offline(ctx context.Context) context.Context {
	return context.WithValue(ctx, offlineKey{}, true)
}

// IsOffline reports whether ctx was made by Offline.
func IsOffline(ctx context.Context) bool {
	return ctx.Value(offlineKey{}) != nil
}

// offline refuses the requests of an Offline ctx, then sends them to next (nil:
// http.DefaultTransport).
type offline struct{ next http.RoundTripper }

func (t offline) RoundTrip(req *http.Request) (*http.Response, error) {
	if IsOffline(req.Context()) {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, fmt.Errorf("%s %s: %w", req.Method, redactURL(req.URL), ErrOffline)
	}
	return cmp.Or(t.next, http.DefaultTransport).RoundTrip(req)
}

type countRequests struct{ next http.RoundTripper }

func (t countRequests) RoundTrip(req *http.Request) (*http.Response, error) {
	if IsOffline(req.Context()) {
		return offline{}.RoundTrip(req)
	}
	counts, _ := req.Context().Value(requestCountKey{}).([]*atomic.Int64)
	for _, n := range counts {
		n.Add(1)
	}
	return t.next.RoundTrip(req)
}

// offlineHeadless is a Lua provider's headless browser, refused under Offline.
type offlineHeadless struct{ headless.Context }

func (h offlineHeadless) Acquire(ctx context.Context) (*rod.Browser, func(), error) {
	if IsOffline(ctx) {
		return nil, nil, fmt.Errorf("headless browser: %w", ErrOffline)
	}
	return h.Context.Acquire(ctx)
}

// DebugTransport is next (nil: http.DefaultTransport) logging every request at debug level
// (--debug), secrets in the url redacted (MangaPlus' unless MANGOPLUS_UNSAFE_SHOW_SECRET=1),
// headers never logged. Without --debug it's next as is.
func DebugTransport(next http.RoundTripper) http.RoundTripper {
	if !log.Enabled(log.LevelDebug) {
		return next
	}
	return netutil.NewLoggingTransport(next, func(format string, a ...any) {
		log.Debug("http: %s", fmt.Sprintf(format, a...))
	}, redactURL)
}

// debugLog logs what answers without a request through DebugTransport (provider cache hits,
// headless browser pages) like its lines; nil without --debug.
func debugLog() func(format string, a ...any) {
	if !log.Enabled(log.LevelDebug) {
		return nil
	}
	return func(format string, a ...any) {
		log.Debug("http: %s", fmt.Sprintf(format, a...))
	}
}

// flareSolverr is the FlareSolverr transport for Lua providers from the config, nil if it's off.
func flareSolverr() func() http.RoundTripper {
	if !config.Providers.Headless.UseFlaresolverr.Get() {
		return nil
	}
	url := config.Providers.Headless.FlaresolverrURL.Get()
	return func() http.RoundTripper {
		// no timeout, each solve has its own; not guarded, the user chose it
		return flaresolverr.NewTransportClient(url, &http.Client{Transport: offline{DebugTransport(nil)}})
	}
}

func redactURL(u *url.URL) string {
	return mangoplus.RedactURL(netutil.RedactURL(u))
}

// common are the options every kind of provider takes from the config.
type common struct {
	UserAgent string
	Filter    luaoptions.Filter
}

// FilterOption changes the config's filters of the providers loaded.
type FilterOption func(*luaoptions.Filter)

func commonOptions(filters ...FilterOption) common {
	c := common{
		UserAgent: config.Download.UserAgent.Get(),
		Filter: luaoptions.Filter{
			NSFW:                    config.Providers.Filter.NSFW.Get(),
			Language:                config.Providers.Filter.Language.Get(),
			AvoidDuplicateChapters:  config.Providers.Filter.AvoidDuplicateChapters.Get(),
			ShowUnavailableChapters: config.Providers.Filter.ShowUnavailableChapters.Get(),
			ShowRetiredChapters:     config.Providers.Filter.ShowRetiredChapters.Get(),
		},
	}
	for _, f := range filters {
		f(&c.Filter)
	}
	return c
}

// LuaOptions are the options of a Lua provider in dir, from the config.
func LuaOptions(dir string, filters ...FilterOption) luaprovider.Options {
	c := commonOptions(filters...)
	return luaprovider.Options{
		HTTPClient:   ProviderHTTPClient(),
		UserAgent:    c.UserAgent,
		CacheStore:   cacheStore,
		PackagePaths: []string{dir},
		Filter:       c.Filter,
		FlareSolverr: flareSolverr(),
		Debug:        debugLog(),
		Settings:     config.ProviderValues,
		Headless:     headlessContext,
	}
}

// headlessContext: Lua providers get a context in the browser mangoprovider's providers
// share, so mangal runs one chromium.
func headlessContext(log *logger.ProviderLogger) luaprovider.HeadlessContext {
	return offlineHeadless{mangorod.NewContext(log)}
}

// SDKOptions are the options of the Lua sdk library outside a provider (mangal script),
// from the config, cached under name. Close the returned closer when done: it closes what
// the scripts opened (e.g. headless browsers).
func SDKOptions(name string) (*sdk.Options, io.Closer, error) {
	store, err := cacheStore(name, name)
	if err != nil {
		return nil, nil, err
	}
	c := commonOptions()
	t := &tracker{}
	return &sdk.Options{
		HTTPClient:   ProviderHTTPClient(),
		CacheStore:   store,
		UserAgent:    c.UserAgent,
		Log:          log.ProviderHook(name),
		Track:        t.track,
		Filter:       c.Filter,
		FlareSolverr: flareSolverr(),
		Debug:        debugLog(),
		Headless: func() headless.Context {
			l := logger.NewLogger()
			l.SetOnLog(log.ProviderHook(""))
			pl := logger.NewProviderLogger(name, name)
			pl.SetLogger(l)
			return headlessContext(pl)
		},
	}, t, nil
}

// tracker closes the resources the sdk opened.
type tracker struct {
	mu      sync.Mutex
	closers []io.Closer
}

func (t *tracker) track(closer io.Closer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closers = append(t.closers, closer)
}

func (t *tracker) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var errs []error
	for _, closer := range t.closers {
		errs = append(errs, closer.Close())
	}
	t.closers = nil
	return errors.Join(errs...)
}
