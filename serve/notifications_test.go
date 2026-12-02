package serve

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/luevano/mangal/v5/web/apiv1"
)

// TestUserNotifications: each user sees and changes only their own notifications.
func TestUserNotifications(t *testing.T) {
	s := newTestServer(t, "")
	addUser(t, s, "a", "a long password", ScopeRead, ScopeProgress)
	addUser(t, s, "b", "a long password", ScopeRead, ScopeProgress)
	h := s.handler(t)
	a, b := basic("a", "a long password"), basic("b", "a long password")
	call := func(who, method, target, body string, out any) {
		t.Helper()
		rec := do(h, method, target, body, "192.0.2.1:1", who, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, target, rec.Code, rec.Body)
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var added apiv1.Notification
	call(a, "POST", "/api/v1/notifications", `{"level":"success","text":"Queued: Berserk"}`, &added)
	call(a, "POST", "/api/v1/notifications", `{"level":"error","text":"not found"}`, nil)
	if rec := do(h, "POST", "/api/v1/notifications", `{"level":"loud","text":"x"}`, "192.0.2.1:1", a, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("a made-up level: %d", rec.Code)
	}

	var count apiv1.NotificationsCount
	call(b, "POST", "/api/v1/notifications/mark", fmt.Sprintf(`{"ids":[%d],"read":true}`, added.Id), &count)
	call(b, "POST", "/api/v1/notifications/clear", `{"all":true}`, nil)
	call(a, "GET", "/api/v1/notifications/unread", "", &count)
	if count.Count != 2 {
		t.Errorf("b changed a's: %d unread", count.Count)
	}
	if rec := do(h, "POST", "/api/v1/notifications/clear", `{}`, "192.0.2.1:1", a, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("an empty pick: %d", rec.Code)
	}

	call(a, "POST", "/api/v1/notifications/mark", fmt.Sprintf(`{"ids":[%d],"read":true}`, added.Id), &count)
	var list []apiv1.Notification
	call(a, "GET", "/api/v1/notifications?unread=true", "", &list)
	if len(list) != 1 || list[0].Text != "not found" {
		t.Errorf("unread: %+v", list)
	}
	call(b, "GET", "/api/v1/notifications", "", &list)
	if len(list) != 0 {
		t.Errorf("b sees: %+v", list)
	}
	call(a, "POST", "/api/v1/notifications/clear", fmt.Sprintf(`{"ids":[%d]}`, added.Id), &count)
	call(a, "GET", "/api/v1/notifications", "", &list)
	if count.Count != 1 || len(list) != 1 {
		t.Errorf("cleared %d, left %+v", count.Count, list)
	}
}
