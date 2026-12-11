package apiconv

import (
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Notification is the notification as the API answers it.
func Notification(n storage.Notification) apiv1.Notification {
	return apiv1.Notification{Id: n.ID, At: n.At, Level: apiv1.NotificationLevel(n.Level), Category: apiv1.NotificationCategory(n.Category),
		Audience: apiv1.NotificationAudience(n.Audience), Text: n.Text, Read: n.Read}
}

// NotificationOf is the API's notification as the store's row.
func NotificationOf(n apiv1.Notification) storage.Notification {
	return storage.Notification{ID: n.Id, At: n.At, Level: string(n.Level), Category: string(n.Category), Audience: string(n.Audience), Text: n.Text, Read: n.Read}
}
