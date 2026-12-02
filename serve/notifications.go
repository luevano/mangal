package serve

import (
	"context"
	"strings"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

func toAPINotification(n storage.Notification) apiv1.Notification {
	return apiv1.Notification{Id: n.ID, At: n.At, Level: apiv1.NotificationLevel(n.Level), Category: apiv1.NotificationCategory(n.Category),
		Audience: apiv1.NotificationAudience(n.Audience), Text: n.Text, Read: n.Read}
}

func notificationsPick(ids *[]int64, all *bool) core.NotificationsPick {
	return core.NotificationsPick{IDs: deref(ids), All: deref(all)}
}

// ListNotifications implements apiv1.StrictServerInterface.
func (a *API) ListNotifications(ctx context.Context, request apiv1.ListNotificationsRequestObject) (apiv1.ListNotificationsResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	f := storage.NotificationsFilter{Unread: deref(p.Unread)}
	for _, c := range deref(p.Category) {
		if !c.Valid() {
			return nil, badRequest("category %q: one of %s", c, strings.Join(storage.NotificationCategories, ", "))
		}
		f.Categories = append(f.Categories, string(c))
	}
	for _, au := range deref(p.Audience) {
		if !au.Valid() {
			return nil, badRequest("audience %q: one of %s", au, strings.Join(storage.NotificationAudiences, ", "))
		}
		f.Audiences = append(f.Audiences, string(au))
	}
	list, err := svc.Notifications.List(ctx, f)
	if err != nil {
		return nil, err
	}
	shown := page(list, p.Limit, nil)
	out := apiv1.ListNotifications200JSONResponse{Total: len(list), Notifications: make([]apiv1.Notification, len(shown))}
	for i, n := range shown {
		out.Notifications[i] = toAPINotification(n)
	}
	return out, nil
}

// CountUnreadNotifications implements apiv1.StrictServerInterface.
func (a *API) CountUnreadNotifications(ctx context.Context, _ apiv1.CountUnreadNotificationsRequestObject) (apiv1.CountUnreadNotificationsResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	n, err := svc.Notifications.Unread(ctx)
	if err != nil {
		return nil, err
	}
	return apiv1.CountUnreadNotifications200JSONResponse{Count: n}, nil
}

// MarkNotifications implements apiv1.StrictServerInterface.
func (a *API) MarkNotifications(ctx context.Context, request apiv1.MarkNotificationsRequestObject) (apiv1.MarkNotificationsResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	n, err := svc.Notifications.Mark(ctx, notificationsPick(b.Ids, b.All), b.Read)
	if err != nil {
		return nil, err
	}
	return apiv1.MarkNotifications200JSONResponse{Count: n}, nil
}

// ClearNotifications implements apiv1.StrictServerInterface.
func (a *API) ClearNotifications(ctx context.Context, request apiv1.ClearNotificationsRequestObject) (apiv1.ClearNotificationsResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	n, err := svc.Notifications.Clear(ctx, notificationsPick(b.Ids, b.All))
	if err != nil {
		return nil, err
	}
	return apiv1.ClearNotifications200JSONResponse{Count: n}, nil
}
