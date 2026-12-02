package serve

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// TestUserNotifications: the server keeps a user's notifications (their job's result),
// each sees and changes only their own, a read-only token too.
func TestUserNotifications(t *testing.T) {
	s := newTestServer(t, "")
	m := jobs.New(context.Background())
	defer m.Shutdown(time.Second)
	s.api.Jobs = m
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{{Name: "ro", Hash: HashToken("r3ad"), Perms: []string{ScopeRead}}}, nil
	}
	addUser(t, s, "a", "a long password", ScopeRead, ScopeProgress)
	addUser(t, s, "m", "a long password", ScopeRead, ScopeBrowse, ScopeDownload, ScopeManage)
	h := s.handler(t)
	a, mgr, ro := basic("a", "a long password"), basic("m", "a long password"), "Bearer r3ad"
	call := func(who, method, target, body string, out any) {
		t.Helper()
		rec := do(h, method, target, body, "192.0.2.1:1", who, nil)
		if rec.Code/100 != 2 {
			t.Fatalf("%s %s: %d %s", method, target, rec.Code, rec.Body)
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	list := func(who string) []apiv1.Notification {
		t.Helper()
		var out apiv1.NotificationList
		call(who, "GET", "/api/v1/notifications", "", &out)
		return out.Notifications
	}

	// m's scan (no library folder here: it fails) is m's notification
	var job apiv1.Job
	call(mgr, "POST", "/api/v1/library/scan", `{}`, &job)
	waitJob(t.Context(), m, job.Id)
	var mine []apiv1.Notification
	for deadline := time.Now().Add(5 * time.Second); len(mine) == 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		mine = list(mgr)
	}
	if len(mine) != 1 || mine[0].Level != apiv1.NotificationLevelError || mine[0].Audience != apiv1.Yours || mine[0].Category != apiv1.NotificationCategoryJob || mine[0].Read {
		t.Fatalf("m's %+v", mine)
	}
	if got := list(a); len(got) != 0 {
		t.Errorf("a sees %+v", got)
	}

	// others' ids change nothing of m's; the read-only token keeps its own
	var count apiv1.NotificationsCount
	call(a, "POST", "/api/v1/notifications/mark", fmt.Sprintf(`{"ids":[%d],"read":true}`, mine[0].Id), &count)
	call(ro, "POST", "/api/v1/notifications/clear", `{"all":true}`, &count)
	call(mgr, "GET", "/api/v1/notifications/unread", "", &count)
	if count.Count != 1 {
		t.Errorf("others changed m's: %d unread", count.Count)
	}
	if got := list(ro); len(got) != 0 {
		t.Errorf("the token sees %+v", got)
	}
	if rec := do(h, "POST", "/api/v1/notifications/clear", `{}`, "192.0.2.1:1", mgr, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("an empty pick: %d", rec.Code)
	}
	// the filters and the limit
	for _, f := range []struct {
		query string
		total int
	}{{"category=job&audience=yours", 1}, {"category=health&category=watch", 0}, {"audience=managers", 0}, {"limit=0", 1}} {
		var got apiv1.NotificationList
		call(mgr, "GET", "/api/v1/notifications?"+f.query, "", &got)
		if got.Total != f.total || len(got.Notifications) != f.total {
			t.Errorf("%s: %+v", f.query, got)
		}
	}
	if rec := do(h, "GET", "/api/v1/notifications?category=nope", "", "192.0.2.1:1", mgr, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("a made-up category: %d", rec.Code)
	}
	call(mgr, "POST", "/api/v1/notifications/mark", `{"all":true,"read":true}`, &count)
	var unread apiv1.NotificationList
	call(mgr, "GET", "/api/v1/notifications?unread=true", "", &unread)
	if count.Count != 1 || unread.Total != 0 {
		t.Errorf("marked %d, unread left %+v", count.Count, unread)
	}
	call(mgr, "POST", "/api/v1/notifications/clear", `{"all":true}`, &count)
	if count.Count != 1 || len(list(mgr)) != 0 {
		t.Errorf("cleared %d", count.Count)
	}
}
