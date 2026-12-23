package serve

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	neturl "net/url"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// trackerLoginFor is how long a started login waits for its paste; an ended one is kept
// trackerLoginKept for the clients waiting on it. trackerWaitFor is how long a wait for it
// answers at most (under a reverse proxy's timeout), the client asks again.
var (
	trackerLoginFor  = 10 * time.Minute
	trackerLoginKept = time.Minute
	trackerWaitFor   = 25 * time.Second
)

// trackerLogins are the logins started through the API waiting for their paste, by user
// and tracker: the login runs on (oauth.Manual) between the requests. The paste comes from
// the user, or from the server's callback (redirect mode server) matching the state of the
// login's authorize url.
type trackerLogins struct {
	mu      sync.Mutex
	pending map[string]*trackerLogin
	// login replaces the trackers' logins in tests
	login func(source string) trackerLoginFunc
}

type trackerLoginFunc func(context.Context, string, oauth.Manual) (metadata.User, error)

type trackerLogin struct {
	user, source string
	// state is the authorize url's, used is true once the callback took it
	state string
	used  bool
	paste chan string
	// ended is closed when the login ends, res is set then; kept is until when it's kept
	ended  chan struct{}
	res    trackerResult
	kept   time.Time
	cancel context.CancelFunc
}

type trackerResult struct {
	user metadata.User
	err  error
}

func (l *trackerLogin) isEnded() bool {
	select {
	case <-l.ended:
		return true
	default:
		return false
	}
}

// send pastes into the login and is how it ended (at once if it ended already).
func (l *trackerLogin) send(ctx context.Context, paste string) (metadata.User, error) {
	select {
	case l.paste <- paste:
	case <-l.ended:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-l.ended:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if l.res.err != nil {
		return nil, unprocessable(l.res.err)
	}
	return l.res.user, nil
}

// start starts the login of the user's tracker (a started one is dropped) and is its
// authorize url.
func (t *trackerLogins) start(ctx context.Context, user, source string) (string, error) {
	login := map[string]trackerLoginFunc{
		"anilist":     anilist.LoginFor,
		"myanimelist": myanimelist.LoginFor,
	}[source]
	if t.login != nil {
		login = t.login(source)
	}
	lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), trackerLoginFor)
	l := &trackerLogin{user: user, source: source, paste: make(chan string), ended: make(chan struct{}), cancel: cancel}
	t.mu.Lock()
	if t.pending == nil {
		t.pending = map[string]*trackerLogin{}
	}
	for key, old := range t.pending {
		if old.isEnded() && time.Now().After(old.kept) {
			delete(t.pending, key)
		}
	}
	if old := t.pending[user+"/"+source]; old != nil {
		old.cancel()
	}
	t.pending[user+"/"+source] = l
	t.mu.Unlock()

	url := make(chan string, 1)
	go func() {
		defer cancel()
		u, err := login(lctx, user, oauth.Manual{Show: func(u string) { url <- u }, Pasted: l.paste})
		l.res = trackerResult{u, err}
		t.mu.Lock()
		l.kept = time.Now().Add(trackerLoginKept)
		t.mu.Unlock()
		close(l.ended)
	}()
	select {
	case u := <-url:
		if parsed, err := neturl.Parse(u); err == nil {
			t.mu.Lock()
			l.state = parsed.Query().Get("state")
			t.mu.Unlock()
		}
		return u, nil
	case <-l.ended:
		t.drop(user, source, l)
		return "", unprocessable(l.res.err)
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// get is the user's started login of the tracker, nil if none (or it ended a while ago).
func (t *trackerLogins) get(user, source string) *trackerLogin {
	t.mu.Lock()
	defer t.mu.Unlock()
	l := t.pending[user+"/"+source]
	if l != nil && l.isEnded() && time.Now().After(l.kept) {
		return nil
	}
	return l
}

func errNoLogin(source string) error {
	return badRequest("no login of %s started (or it waited too long): start it again", source)
}

// finish sends the paste to the user's started login and is how it ended.
func (t *trackerLogins) finish(ctx context.Context, user, source, paste string) (metadata.User, error) {
	l := t.get(user, source)
	if l == nil {
		return nil, errNoLogin(source)
	}
	return l.send(ctx, paste)
}

// wait is how the user's started login ended, nil and no error when it still runs after
// trackerWaitFor.
func (t *trackerLogins) wait(ctx context.Context, user, source string) (metadata.User, error) {
	l := t.get(user, source)
	if l == nil {
		return nil, errNoLogin(source)
	}
	timer := time.NewTimer(trackerWaitFor)
	defer timer.Stop()
	select {
	case <-l.ended:
	case <-timer.C:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if l.res.err != nil {
		return nil, unprocessable(l.res.err)
	}
	return l.res.user, nil
}

// errStateUsed is a callback whose login took a callback already, ended or was started
// again.
var errStateUsed = errors.New("this login already got its answer, ended or was started again: start it again in mangal")

// byState is the running login of the tracker whose authorize url has the state, taken
// (single use): nil when none has it.
func (t *trackerLogins) byState(source, state string) (*trackerLogin, error) {
	if state == "" {
		return nil, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range t.pending {
		if l.source != source || subtle.ConstantTimeCompare([]byte(l.state), []byte(state)) != 1 || l.isEnded() && time.Now().After(l.kept) {
			continue
		}
		if l.used || l.isEnded() {
			return nil, errStateUsed
		}
		l.used = true
		return l, nil
	}
	return nil, nil
}

func (t *trackerLogins) drop(user, source string, l *trackerLogin) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pending[user+"/"+source] == l {
		delete(t.pending, user+"/"+source)
	}
	l.cancel()
}

// trackerUser is the mangal user whose trackers the request has; a token of nobody's has
// none.
func trackerUser(ctx context.Context) (string, error) {
	id, _ := identityOf(ctx)
	if id.Kind == KindToken && id.Owner == "" {
		return "", newAPIError(http.StatusForbidden, CodeForbidden, "an API token of no user has no tracker accounts")
	}
	return core.HistoryUser(ctx), nil
}

// ListMyAccounts implements apiv1.StrictServerInterface.
func (a *API) ListMyAccounts(ctx context.Context, _ apiv1.ListMyAccountsRequestObject) (apiv1.ListMyAccountsResponseObject, error) {
	user, err := trackerUser(ctx)
	if err != nil {
		return nil, err
	}
	list, err := client.Trackers(user)
	if err != nil {
		return nil, err
	}
	out := apiv1.ListMyAccounts200JSONResponse{}
	for _, t := range list {
		o := apiv1.TrackerAccount{Source: t.Source, Name: t.Name, Login: apiv1.TrackerAccountLogin(t.Login), Ready: t.Ready}
		if t.Account != "" {
			o.Account, o.Expired = &t.Account, new(t.Expired())
		}
		if !t.Expires.IsZero() {
			o.Expires = &t.Expires
		}
		out = append(out, o)
	}
	return out, nil
}

// LoginMyAccount implements apiv1.StrictServerInterface.
func (a *API) LoginMyAccount(ctx context.Context, request apiv1.LoginMyAccountRequestObject) (apiv1.LoginMyAccountResponseObject, error) {
	user, err := trackerUser(ctx)
	if err != nil {
		return nil, err
	}
	source := string(request.Source)
	b := deref(request.Body)
	var u metadata.User
	switch {
	case source == "kitsu", source == "mangaupdates":
		login := kitsu.LoginPasswordFor
		if source == "mangaupdates" {
			login = mangaupdates.LoginPasswordFor
		}
		u, err = login(ctx, user, deref(b.Name), deref(b.Password))
		if errors.Is(err, metadata.ErrUnauthorized) {
			return nil, unprocessable(fmt.Errorf("%s: wrong name or password", source))
		}
		if err != nil {
			return nil, unprocessable(err)
		}
	case deref(b.Wait):
		if u, err = a.trackers.wait(ctx, user, source); err != nil {
			return nil, err
		}
		if u == nil {
			return apiv1.LoginMyAccount200JSONResponse{Waiting: new(true)}, nil
		}
		// logged in (and logged) when it ended
		return apiv1.LoginMyAccount200JSONResponse{Account: new(u.Name())}, nil
	case deref(b.Paste) == "":
		url, err := a.trackers.start(ctx, user, source)
		if err != nil {
			return nil, err
		}
		return apiv1.LoginMyAccount200JSONResponse{Url: &url}, nil
	default:
		// its errors are the API's already
		if u, err = a.trackers.finish(ctx, user, source, deref(b.Paste)); err != nil {
			return nil, err
		}
	}
	name := u.Name()
	log.Info("%s logged into %s as %q", user, source, name)
	return apiv1.LoginMyAccount200JSONResponse{Account: &name}, nil
}

// LogoutMyAccount implements apiv1.StrictServerInterface.
func (a *API) LogoutMyAccount(ctx context.Context, request apiv1.LogoutMyAccountRequestObject) (apiv1.LogoutMyAccountResponseObject, error) {
	user, err := trackerUser(ctx)
	if err != nil {
		return nil, err
	}
	logout := map[apiv1.LogoutMyAccountParamsSource]func(context.Context, string) error{
		"anilist": anilist.LogoutFor, "kitsu": kitsu.LogoutFor, "myanimelist": myanimelist.LogoutFor,
		"mangaupdates": mangaupdates.LogoutFor,
	}[request.Source]
	if err := logout(ctx, user); err != nil {
		return nil, err
	}
	return apiv1.LogoutMyAccount204Response{}, nil
}

func toAPIClient(c core.APIClient) apiv1.APIClient {
	o := apiv1.APIClient{Source: apiv1.APIClientSource(c.Source), Name: c.Name, Configured: c.ID != "", Secret: c.Secret,
		RedirectUrl: c.RedirectURL, RegisterUrl: c.RegisterURL}
	if c.ID != "" {
		o.Id = &c.ID
	}
	if c.Redirect != "" {
		o.Redirect = new(apiv1.APIClientRedirect(c.Redirect))
	}
	return o
}

// ListAPIClients implements apiv1.StrictServerInterface.
func (a *API) ListAPIClients(ctx context.Context, _ apiv1.ListAPIClientsRequestObject) (apiv1.ListAPIClientsResponseObject, error) {
	list, err := core.NewAccounts().APIClients(ctx)
	if err != nil {
		return nil, err
	}
	out := apiv1.ListAPIClients200JSONResponse{}
	for _, c := range list {
		out = append(out, toAPIClient(c))
	}
	return out, nil
}

// SetAPIClient implements apiv1.StrictServerInterface: the one secret set over HTTP, as
// every user's login needs the client (never answered, never logged).
func (a *API) SetAPIClient(ctx context.Context, request apiv1.SetAPIClientRequestObject) (apiv1.SetAPIClientResponseObject, error) {
	b := deref(request.Body)
	if strings.TrimSpace(b.Id) == "" {
		return nil, badRequest("id is needed (DELETE removes the client)")
	}
	if err := a.setAPIClient(ctx, request.Source, b.Id, b.Secret); err != nil {
		return nil, err
	}
	list, err := core.NewAccounts().APIClients(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.Source == request.Source {
			return apiv1.SetAPIClient200JSONResponse(toAPIClient(c)), nil
		}
	}
	return nil, errors.New("the saved client isn't listed")
}

// RemoveAPIClient implements apiv1.StrictServerInterface.
func (a *API) RemoveAPIClient(ctx context.Context, request apiv1.RemoveAPIClientRequestObject) (apiv1.RemoveAPIClientResponseObject, error) {
	if err := a.setAPIClient(ctx, request.Source, "", new("")); err != nil {
		return nil, err
	}
	return apiv1.RemoveAPIClient204Response{}, nil
}

func (a *API) setAPIClient(ctx context.Context, source, id string, secret *string) error {
	err := core.NewAccounts().SetAPIClient(ctx, source, id, secret)
	if errors.Is(err, core.ErrInvalid) {
		return badRequest("%w", err)
	}
	if err != nil {
		return err
	}
	if id == "" {
		log.Info("the %s API client removed through the API", source)
	} else {
		log.Info("the %s API client set through the API", source)
	}
	return nil
}

// trackerCallbacks are the trackers' redirects in mode server (metadata.<source>.redirect),
// by the path of serve.url they come back to.
var trackerCallbacks = map[string]struct{ source, name string }{
	oauth.AnilistCallbackPath:     {"anilist", "AniList"},
	oauth.MyAnimeListCallbackPath: {"myanimelist", "MyAnimeList"},
}

// registerTrackerCallbacks serves the trackers' redirects. Public: the browser coming back
// may have no session, the login's unguessable state (single use) is what ties the answer
// to the user who started it.
func (a *API) registerTrackerCallbacks(e *echo.Echo) {
	for path, t := range trackerCallbacks {
		e.GET(path, a.trackerCallback(t.source, t.name))
		e.POST(path, a.trackerCallback(t.source, t.name))
	}
}

// the tracker's answers a login takes, as a paste
var callbackParams = []string{"code", "state", "error", "error_description", "access_token", "token_type", "expires_in"}

func (a *API) trackerCallback(source, name string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		h := c.Response().Header()
		// the code is in the address: kept out of other sites and caches
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		// AniList's implicit grant sends the token in the fragment, only the browser sees it
		if r.Method == http.MethodGet && r.URL.RawQuery == "" {
			return c.HTML(http.StatusOK, postFragment)
		}
		answer := neturl.Values{}
		for _, k := range callbackParams {
			if v := c.FormValue(k); v != "" {
				answer.Set(k, v)
			}
		}
		page := func(status int, title, message, code string) error {
			var b strings.Builder
			if err := callbackPage.Execute(&b, map[string]string{"Title": title, "Message": message, "Code": code}); err != nil {
				return err
			}
			return c.HTML(status, b.String())
		}
		l, err := a.trackers.byState(source, answer.Get("state"))
		switch {
		case err != nil:
			return page(http.StatusBadRequest, name+" login", err.Error(), "")
		case l == nil && answer.Get("error") != "":
			return page(http.StatusBadRequest, name+" login", name+" answered: "+answer.Get("error")+" "+answer.Get("error_description"), "")
		case l == nil && answer.Get("code") != "":
			// a login of another mangal using the same API client (one redirect URL per client)
			return page(http.StatusOK, name+" login", "No login started on this server waits for this answer. If you started it in another mangal (mangal "+source+" login), paste this code there:", answer.Get("code"))
		case l == nil:
			return page(http.StatusBadRequest, name+" login", "No login started on this server waits for this answer: start it again in mangal.", "")
		}
		u, err := l.send(r.Context(), answer.Encode())
		if err != nil {
			return page(http.StatusBadRequest, name+" login", "The login failed: "+err.Error(), "")
		}
		log.Info("%s logged into %s as %q (the server's callback)", l.user, source, u.Name())
		return page(http.StatusOK, name+" login", "Logged in to "+name+" as "+u.Name()+", you can close this tab.", "")
	}
}

var callbackPage = template.Must(template.New("callback").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}}</title>
<style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:3rem auto;padding:0 1rem}code{font-size:1.1rem;word-break:break-all;user-select:all}</style></head>
<body><h1>{{.Title}}</h1><p>{{.Message}}</p>{{if .Code}}<p><code>{{.Code}}</code></p>{{end}}</body></html>`))

// postFragment sends the fragment (the implicit grant's token) back as a POST: out of the
// browser's history and the request log
const postFragment = `<!doctype html>
<html><head><meta charset="utf-8"><title>Logging in</title></head><body>Logging in...
<script>
var hash = location.hash.substring(1);
history.replaceState(null, '', location.pathname);
fetch(location.pathname, {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'}, body: hash})
  .then(function (r) { return r.text(); })
  .then(function (t) { document.open(); document.write(t); document.close(); });
</script></body></html>`

// tracking is the request's tracking (its user's), refused to a token of nobody's.
func (a *API) tracking(ctx context.Context) (core.Tracking, error) {
	if _, err := trackerUser(ctx); err != nil {
		return nil, err
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	return c.Tracking, nil
}

func libraryKey(id int64) storage.TrackKey { return storage.TrackKey{Manga: id} }

func providerKey(provider, mangaID string) storage.TrackKey {
	return storage.TrackKey{Provider: provider, MangaID: mangaID}
}

// GetMyTrackerReads implements apiv1.StrictServerInterface.
func (a *API) GetMyTrackerReads(ctx context.Context, request apiv1.GetMyTrackerReadsRequestObject) (apiv1.GetMyTrackerReadsResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	out, err := t.Reads(ctx, deref(request.Params.Manga))
	if err != nil {
		return nil, err
	}
	return apiv1.GetMyTrackerReads200JSONResponse(out), nil
}

// SetMyTrackerReads implements apiv1.StrictServerInterface.
func (a *API) SetMyTrackerReads(ctx context.Context, request apiv1.SetMyTrackerReadsRequestObject) (apiv1.SetMyTrackerReadsResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	out, err := t.SetReads(ctx, request.Id, deref(request.Body).Off)
	if err != nil {
		return nil, err
	}
	return apiv1.SetMyTrackerReads200JSONResponse(out), nil
}

// SyncMyTrackerReads implements apiv1.StrictServerInterface.
func (a *API) SyncMyTrackerReads(ctx context.Context, request apiv1.SyncMyTrackerReadsRequestObject) (apiv1.SyncMyTrackerReadsResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	out, err := t.SyncReads(ctx, deref(request.Body))
	if err != nil {
		return nil, err
	}
	return apiv1.SyncMyTrackerReads200JSONResponse(out), nil
}

// ListLibraryTracking implements apiv1.StrictServerInterface.
func (a *API) ListLibraryTracking(ctx context.Context, request apiv1.ListLibraryTrackingRequestObject) (apiv1.ListLibraryTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	list, err := t.Of(ctx, libraryKey(request.Id), deref(request.Params.Remote))
	if err != nil {
		return nil, err
	}
	return apiv1.ListLibraryTracking200JSONResponse(list), nil
}

// SetLibraryTracking implements apiv1.StrictServerInterface.
func (a *API) SetLibraryTracking(ctx context.Context, request apiv1.SetLibraryTrackingRequestObject) (apiv1.SetLibraryTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	tr, err := t.Set(ctx, libraryKey(request.Id), string(request.Tracker), deref(request.Body))
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryTracking200JSONResponse(tr), nil
}

// RemoveLibraryTracking implements apiv1.StrictServerInterface.
func (a *API) RemoveLibraryTracking(ctx context.Context, request apiv1.RemoveLibraryTrackingRequestObject) (apiv1.RemoveLibraryTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	if err := t.Off(ctx, libraryKey(request.Id), string(request.Tracker), deref(request.Params.OnTracker)); err != nil {
		return nil, err
	}
	return apiv1.RemoveLibraryTracking204Response{}, nil
}

// SyncLibraryTracking implements apiv1.StrictServerInterface.
func (a *API) SyncLibraryTracking(ctx context.Context, request apiv1.SyncLibraryTrackingRequestObject) (apiv1.SyncLibraryTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	out, err := t.Sync(ctx, libraryKey(request.Id))
	if err != nil {
		return nil, err
	}
	return apiv1.SyncLibraryTracking200JSONResponse(out), nil
}

// ListProviderTracking implements apiv1.StrictServerInterface.
func (a *API) ListProviderTracking(ctx context.Context, request apiv1.ListProviderTrackingRequestObject) (apiv1.ListProviderTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	list, err := t.Of(ctx, providerKey(request.Provider, request.Params.MangaId), deref(request.Params.Remote))
	if err != nil {
		return nil, err
	}
	return apiv1.ListProviderTracking200JSONResponse(list), nil
}

// SetProviderTracking implements apiv1.StrictServerInterface.
func (a *API) SetProviderTracking(ctx context.Context, request apiv1.SetProviderTrackingRequestObject) (apiv1.SetProviderTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	tr, err := t.Set(ctx, providerKey(request.Provider, request.Params.MangaId), string(request.Tracker), deref(request.Body))
	if err != nil {
		return nil, err
	}
	return apiv1.SetProviderTracking200JSONResponse(tr), nil
}

// RemoveProviderTracking implements apiv1.StrictServerInterface.
func (a *API) RemoveProviderTracking(ctx context.Context, request apiv1.RemoveProviderTrackingRequestObject) (apiv1.RemoveProviderTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	if err := t.Off(ctx, providerKey(request.Provider, request.Params.MangaId), string(request.Tracker), deref(request.Params.OnTracker)); err != nil {
		return nil, err
	}
	return apiv1.RemoveProviderTracking204Response{}, nil
}

// SyncProviderTracking implements apiv1.StrictServerInterface.
func (a *API) SyncProviderTracking(ctx context.Context, request apiv1.SyncProviderTrackingRequestObject) (apiv1.SyncProviderTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	out, err := t.Sync(ctx, providerKey(request.Provider, request.Params.MangaId))
	if err != nil {
		return nil, err
	}
	return apiv1.SyncProviderTracking200JSONResponse(out), nil
}

// SyncMyTracking implements apiv1.StrictServerInterface.
func (a *API) SyncMyTracking(ctx context.Context, _ apiv1.SyncMyTrackingRequestObject) (apiv1.SyncMyTrackingResponseObject, error) {
	t, err := a.tracking(ctx)
	if err != nil {
		return nil, err
	}
	out, err := t.Sync(ctx, storage.TrackKey{})
	if err != nil {
		return nil, err
	}
	return apiv1.SyncMyTracking200JSONResponse(out), nil
}
