package apiconv

import (
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Notification is the notification as the API answers it.
func Notification(n storage.Notification) apiv1.Notification {
	out := apiv1.Notification{Id: n.ID, At: n.At, Level: apiv1.NotificationLevel(n.Level), Category: apiv1.NotificationCategory(n.Category),
		Audience: apiv1.NotificationAudience(n.Audience), Text: n.Text, Read: n.Read}
	if n.Subject.Kind != "" {
		out.Subject = &apiv1.NotificationSubject{Kind: apiv1.NotificationSubjectKind(n.Subject.Kind), Id: n.Subject.ID, Of: optString(n.Subject.Of), Gone: optTrue(n.Gone), Manga: n.Manga}
	}
	return out
}

// NotificationOf is the API's notification as the store's row.
func NotificationOf(n apiv1.Notification) storage.Notification {
	out := storage.Notification{ID: n.Id, At: n.At, Level: string(n.Level), Category: string(n.Category), Audience: string(n.Audience), Text: n.Text, Read: n.Read}
	if s := n.Subject; s != nil {
		out.Subject = storage.Subject{Kind: string(s.Kind), ID: s.Id, Of: deref(s.Of)}
		out.Gone = deref(s.Gone)
		out.Manga = s.Manga
	}
	return out
}
