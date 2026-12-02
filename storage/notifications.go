package storage

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// NotificationsKept is how many notifications a user keeps: adding one drops the oldest
// past it.
const NotificationsKept = 500

// The levels of a notification.
const (
	LevelInfo    = "info"
	LevelSuccess = "success"
	LevelWarning = "warning"
	LevelError   = "error"
)

// notificationsTable: a user's notifications, theirs to read and clear: the results of
// what they did, and (server) what the server did or found (a watch's new chapters, its
// jobs), a copy each.
const notificationsTable = `CREATE TABLE notifications (
	id     INTEGER PRIMARY KEY,
	user   TEXT NOT NULL,
	at     INTEGER NOT NULL,
	level  TEXT NOT NULL,
	text   TEXT NOT NULL,
	server INTEGER NOT NULL DEFAULT 0,
	read   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX notifications_user ON notifications (user, id);
INSERT INTO revisions (topic) VALUES ('notifications');
CREATE TRIGGER rev_notifications_insert AFTER INSERT ON notifications BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'notifications'; END;
CREATE TRIGGER rev_notifications_update AFTER UPDATE ON notifications BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'notifications'; END;
CREATE TRIGGER rev_notifications_delete AFTER DELETE ON notifications BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'notifications'; END`

// Notification is something the user was told.
type Notification struct {
	ID    int64
	At    time.Time
	Level string
	Text  string
	// Server is the server's (what it did or found), not a result of the user's own work.
	Server bool
	Read   bool
}

// Notifications are a user's notifications (each user of mangal serve has their own).
type Notifications struct {
	DB   *DB
	User string
}

// Add keeps a notification of the user's own work, unread, dropping the oldest past
// NotificationsKept.
func (n Notifications) Add(level, text string, at time.Time) (Notification, error) {
	out := Notification{At: at, Level: level, Text: text}
	err := n.DB.InTx(func(tx *sql.Tx) error {
		var err error
		out.ID, err = addNotification(tx, n.User, out)
		return err
	})
	if err != nil {
		return Notification{}, fmt.Errorf("add a notification: %w", err)
	}
	return out, nil
}

// NotifyUsers keeps a server notification for every user with the permission (read is
// everyone's, manage the managers' and admins').
func NotifyUsers(db *DB, perm, level, text string, at time.Time) error {
	err := db.InTx(func(tx *sql.Tx) error {
		users, err := queryAll(tx, func(rows *sql.Rows) (string, error) {
			var name string
			return name, rows.Scan(&name)
		}, `SELECT name FROM serve_users WHERE ',' || perms || ',' LIKE '%,' || ? || ',%' OR ',' || perms || ',' LIKE '%,admin,%' ORDER BY name`, perm)
		if err != nil {
			return err
		}
		for _, user := range users {
			if _, err := addNotification(tx, user, Notification{At: at, Level: level, Text: text, Server: true}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("notify the users with %s: %w", perm, err)
	}
	return nil
}

// addNotification adds n for the user, dropping their oldest past NotificationsKept.
func addNotification(tx *sql.Tx, user string, n Notification) (int64, error) {
	res, err := tx.Exec(`INSERT INTO notifications (user, at, level, text, server) VALUES (?, ?, ?, ?, ?)`, user, n.At.UnixMilli(), n.Level, n.Text, n.Server)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(`DELETE FROM notifications WHERE user = ?1 AND id <= (SELECT id FROM notifications WHERE user = ?1 ORDER BY id DESC LIMIT 1 OFFSET ?2)`,
		user, NotificationsKept)
	return id, err
}

// List is the notifications, newest first: only the unread ones with unread.
func (n Notifications) List(unread bool) ([]Notification, error) {
	query := `SELECT id, at, level, text, server, read FROM notifications WHERE user = ?`
	if unread {
		query += ` AND NOT read`
	}
	list, err := queryAll(n.DB, func(rows *sql.Rows) (Notification, error) {
		var x Notification
		var at int64
		err := rows.Scan(&x.ID, &at, &x.Level, &x.Text, &x.Server, &x.Read)
		x.At = time.UnixMilli(at)
		return x, err
	}, query+` ORDER BY id DESC`, n.User)
	if err != nil {
		return nil, fmt.Errorf("list the notifications: %w", err)
	}
	return list, nil
}

// Unread is how many are unread.
func (n Notifications) Unread() (int, error) {
	var count int
	if err := n.DB.QueryRow(`SELECT count(*) FROM notifications WHERE user = ? AND NOT read`, n.User).Scan(&count); err != nil {
		return 0, fmt.Errorf("count the unread notifications: %w", err)
	}
	return count, nil
}

// Mark marks the notifications with the ids (every one when nil) read or unread, and is
// how many changed.
func (n Notifications) Mark(ids []int64, read bool) (int, error) {
	cond, args := n.which(ids)
	res, err := n.DB.Exec(`UPDATE notifications SET read = ? WHERE read != ? AND `+cond, append([]any{read, read}, args...)...)
	if err != nil {
		return 0, fmt.Errorf("mark the notifications: %w", err)
	}
	count, _ := res.RowsAffected()
	return int(count), nil
}

// Clear removes the notifications with the ids (every one when nil), and is how many.
func (n Notifications) Clear(ids []int64) (int, error) {
	cond, args := n.which(ids)
	res, err := n.DB.Exec(`DELETE FROM notifications WHERE `+cond, args...)
	if err != nil {
		return 0, fmt.Errorf("clear the notifications: %w", err)
	}
	count, _ := res.RowsAffected()
	return int(count), nil
}

// which is the condition of the user's notifications with the ids (every one when nil).
func (n Notifications) which(ids []int64) (string, []any) {
	args := []any{n.User}
	if ids == nil {
		return `user = ?`, args
	}
	for _, id := range ids {
		args = append(args, id)
	}
	return `user = ? AND id IN (NULL` + strings.Repeat(`, ?`, len(ids)) + `)`, args
}
