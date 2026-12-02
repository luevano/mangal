package serve

import (
	"context"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

func toAPINotification(n storage.Notification) apiv1.Notification {
	return apiv1.Notification{Id: n.ID, At: n.At, Level: apiv1.NotificationLevel(n.Level), Text: n.Text, Read: n.Read}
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
	list, err := svc.Notifications.List(ctx, deref(request.Params.Unread))
	if err != nil {
		return nil, err
	}
	out := make(apiv1.ListNotifications200JSONResponse, len(list))
	for i, n := range list {
		out[i] = toAPINotification(n)
	}
	return out, nil
}

// AddNotification implements apiv1.StrictServerInterface.
func (a *API) AddNotification(ctx context.Context, request apiv1.AddNotificationRequestObject) (apiv1.AddNotificationResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	n, err := svc.Notifications.Add(ctx, string(b.Level), b.Text)
	if err != nil {
		return nil, err
	}
	return apiv1.AddNotification200JSONResponse(toAPINotification(n)), nil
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
