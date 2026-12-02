package remote

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteNotifications are the token's user's notifications on the server.
type remoteNotifications struct{ c *Client }

func notificationOf(n apiv1.Notification) storage.Notification {
	return storage.Notification{ID: n.Id, At: n.At, Level: string(n.Level), Category: string(n.Category), Audience: string(n.Audience), Text: n.Text, Read: n.Read}
}

func (n remoteNotifications) List(ctx context.Context, f storage.NotificationsFilter) ([]storage.Notification, error) {
	params := &apiv1.ListNotificationsParams{Unread: opt(f.Unread)}
	for _, c := range f.Categories {
		params.Category = appendOpt(params.Category, apiv1.NotificationCategory(c))
	}
	for _, a := range f.Audiences {
		params.Audience = appendOpt(params.Audience, apiv1.NotificationAudience(a))
	}
	r, err := n.c.API.ListNotificationsWithResponse(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	out := make([]storage.Notification, len(list.Notifications))
	for i, x := range list.Notifications {
		out[i] = notificationOf(x)
	}
	return out, nil
}

func (n remoteNotifications) Unread(ctx context.Context) (int, error) {
	r, err := n.c.API.CountUnreadNotificationsWithResponse(ctx)
	if err != nil {
		return 0, fmt.Errorf("mangal serve: %w", err)
	}
	out, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return out.Count, err
}

func (n remoteNotifications) Mark(ctx context.Context, pick core.NotificationsPick, read bool) (int, error) {
	r, err := n.c.API.MarkNotificationsWithResponse(ctx, apiv1.NotificationsMarkRequest{Ids: optList(pick.IDs), All: opt(pick.All), Read: read})
	if err != nil {
		return 0, fmt.Errorf("mangal serve: %w", err)
	}
	out, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return out.Count, err
}

func (n remoteNotifications) Clear(ctx context.Context, pick core.NotificationsPick) (int, error) {
	r, err := n.c.API.ClearNotificationsWithResponse(ctx, apiv1.NotificationsPick{Ids: optList(pick.IDs), All: opt(pick.All)})
	if err != nil {
		return 0, fmt.Errorf("mangal serve: %w", err)
	}
	out, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return out.Count, err
}

func appendOpt[T any](list *[]T, v T) *[]T {
	if list == nil {
		list = &[]T{}
	}
	*list = append(*list, v)
	return list
}
