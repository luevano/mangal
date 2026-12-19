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

// What a notification is about.
const (
	CategoryChange   = "change"
	CategoryJob      = "job"
	CategoryDownload = "download"
	CategoryWatch    = "watch"
	CategoryHealth   = "health"
)

// NotificationCategories are every category.
var NotificationCategories = []string{CategoryChange, CategoryJob, CategoryDownload, CategoryWatch, CategoryHealth}

// Whom a notification was addressed to: the user alone (their own work's result), or each
// user of a group a copy (the server's).
const (
	AudienceYours    = "yours"
	AudienceEveryone = "everyone"
	AudienceManagers = "managers"
	AudienceAdmins   = "admins"
)

// NotificationAudiences are every audience.
var NotificationAudiences = []string{AudienceYours, AudienceEveryone, AudienceManagers, AudienceAdmins}

// notificationsTable: a user's notifications, theirs to read and clear: the results of
// what they did, and what the server did or found (a watch's new chapters, its jobs, the
// health errors), a copy each; health_notified are the health errors told already.
const notificationsTable = `CREATE TABLE notifications (
	id       INTEGER PRIMARY KEY,
	user     TEXT NOT NULL,
	at       INTEGER NOT NULL,
	level    TEXT NOT NULL,
	category TEXT NOT NULL,
	audience TEXT NOT NULL,
	text     TEXT NOT NULL,
	read     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX notifications_user ON notifications (user, id);
CREATE TABLE health_notified (
	key     TEXT PRIMARY KEY,
	network INTEGER NOT NULL
);
INSERT INTO revisions (topic) VALUES ('notifications');
CREATE TRIGGER rev_notifications_insert AFTER INSERT ON notifications BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'notifications'; END;
CREATE TRIGGER rev_notifications_update AFTER UPDATE ON notifications BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'notifications'; END;
CREATE TRIGGER rev_notifications_delete AFTER DELETE ON notifications BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'notifications'; END`

// The kinds of a notification's subject.
const (
	SubjectManga         = "manga"
	SubjectWatch         = "watch"
	SubjectJob           = "job"
	SubjectOp            = "op"
	SubjectHealth        = "health"
	SubjectProviderManga = "provider-manga"
)

// NotificationSubjects are every subject kind.
var NotificationSubjects = []string{SubjectManga, SubjectWatch, SubjectJob, SubjectOp, SubjectHealth, SubjectProviderManga}

// Subject is the one item a notification is about, zero for none (its category's page).
type Subject struct {
	// Kind is a Subject* kind.
	Kind string
	// ID is the library manga's, watch's, job's or operation's id, the health finding's
	// key or the provider's manga id.
	ID string
	// Of is what the id is in: a job's kind, a provider manga's provider.
	Of string
}

// About is what n is about for a list: "manga 7", "job 3 (scan)", "(gone)" at the end
// when it is; "" for nothing.
func (n Notification) About() string {
	s := n.Subject
	if s.Kind == "" {
		return ""
	}
	out := s.Kind + " " + s.ID
	if s.Of != "" {
		out += " (" + s.Of + ")"
	}
	if n.Gone {
		out += " (gone)"
	}
	return out
}

// notificationSubject (MANGA-127): what a notification is about, empty on older ones.
const notificationSubject = `ALTER TABLE notifications ADD COLUMN subject_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN subject_id TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN subject_of TEXT NOT NULL DEFAULT ''`

// Notification is something the user was told.
type Notification struct {
	ID       int64
	At       time.Time
	Level    string
	Category string
	// Audience is whom it was for: AudienceYours, else a group (the server's).
	Audience string
	Text     string
	Read     bool
	Subject  Subject
	// Gone is true when the subject no longer exists (a removed manga, watch, operation or
	// job), set when listed.
	Gone bool
	// Manga is the library manga a manga subject is, set when listed; nil for other
	// subjects and a gone manga.
	Manga *MangaRef
}

// NotificationsFilter picks notifications: only the unread ones, only these categories
// and audiences (any when empty).
type NotificationsFilter struct {
	Unread     bool
	Categories []string
	Audiences  []string
}

// Notifications are a user's notifications (each user of mangal serve has their own).
type Notifications struct {
	DB   *DB
	User string
}

// Add keeps a notification of the user's own work, unread, dropping the oldest past
// NotificationsKept.
func (n Notifications) Add(category, level, text string, at time.Time) (Notification, error) {
	return n.AddAbout(Subject{}, category, level, text, at)
}

// AddAbout is Add of a notification about the subject.
func (n Notifications) AddAbout(about Subject, category, level, text string, at time.Time) (Notification, error) {
	out := Notification{At: at, Level: level, Category: category, Audience: AudienceYours, Text: text, Subject: about}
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

// audiencePerm is the permission of the audience's users (admin has every one).
var audiencePerm = map[string]string{AudienceEveryone: "read", AudienceManagers: "manage", AudienceAdmins: "admin"}

// NotifyUsers keeps a notification for every user of the audience (AudienceEveryone,
// AudienceManagers: manage or admin, AudienceAdmins), a copy each.
func NotifyUsers(db *DB, audience, category, level, text string, at time.Time) error {
	return NotifyUsersAbout(db, Subject{}, audience, category, level, text, at)
}

// NotifyUsersAbout is NotifyUsers of a notification about the subject.
func NotifyUsersAbout(db *DB, about Subject, audience, category, level, text string, at time.Time) error {
	perm, ok := audiencePerm[audience]
	if !ok {
		return fmt.Errorf("notify %q: not a group", audience)
	}
	err := db.InTx(func(tx *sql.Tx) error {
		users, err := queryAll(tx, func(rows *sql.Rows) (string, error) {
			var name string
			return name, rows.Scan(&name)
		}, `SELECT name FROM serve_users WHERE ',' || perms || ',' LIKE '%,' || ? || ',%' OR ',' || perms || ',' LIKE '%,admin,%' ORDER BY name`, perm)
		if err != nil {
			return err
		}
		for _, user := range users {
			if _, err := addNotification(tx, user, Notification{At: at, Level: level, Category: category, Audience: audience, Text: text, Subject: about}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("notify the %s: %w", audience, err)
	}
	return nil
}

// addNotification adds n for the user, dropping their oldest past NotificationsKept.
func addNotification(tx *sql.Tx, user string, n Notification) (int64, error) {
	res, err := tx.Exec(`INSERT INTO notifications (user, at, level, category, audience, text, subject_kind, subject_id, subject_of) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user, n.At.UnixMilli(), n.Level, n.Category, n.Audience, n.Text, n.Subject.Kind, n.Subject.ID, n.Subject.Of)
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

// List is the notifications the filter picks, newest first.
func (n Notifications) List(f NotificationsFilter) ([]Notification, error) {
	query, args := `SELECT n.id, at, level, category, audience, text, read, subject_kind, subject_id, subject_of, `+subjectGone+`,
	m.id, m.title, coalesce(s.slug, '')
FROM notifications n LEFT JOIN library_mangas m ON subject_kind = 'manga' AND m.id = CAST(subject_id AS INTEGER)
	LEFT JOIN library_slugs s ON s.manga = m.id
WHERE user = ?`, []any{n.User}
	if f.Unread {
		query += ` AND NOT read`
	}
	for col, values := range map[string][]string{"category": f.Categories, "audience": f.Audiences} {
		if len(values) != 0 {
			query += ` AND ` + col + ` IN (NULL` + strings.Repeat(`, ?`, len(values)) + `)`
			for _, v := range values {
				args = append(args, v)
			}
		}
	}
	list, err := queryAll(n.DB, func(rows *sql.Rows) (Notification, error) {
		var x Notification
		var at int64
		var mid sql.NullInt64
		var title sql.NullString
		var ref MangaRef
		err := rows.Scan(&x.ID, &at, &x.Level, &x.Category, &x.Audience, &x.Text, &x.Read, &x.Subject.Kind, &x.Subject.ID, &x.Subject.Of, &x.Gone,
			&mid, &title, &ref.Slug)
		if mid.Valid {
			ref.ID, ref.Title = mid.Int64, title.String
			x.Manga = &ref
		}
		x.At = time.UnixMilli(at)
		return x, err
	}, query+` ORDER BY n.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list the notifications: %w", err)
	}
	return list, nil
}

// subjectGone is whether a notification's subject in this db no longer exists.
const subjectGone = `CASE subject_kind
	WHEN 'manga' THEN NOT EXISTS (SELECT 1 FROM library_mangas WHERE id = CAST(subject_id AS INTEGER))
	WHEN 'watch' THEN NOT EXISTS (SELECT 1 FROM watches WHERE id = CAST(subject_id AS INTEGER))
	WHEN 'op' THEN NOT EXISTS (SELECT 1 FROM journal WHERE id = CAST(subject_id AS INTEGER))
	ELSE 0 END`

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

// HealthNotified are the health errors told already (by finding key), so a finding is told
// once while it lasts.
type HealthNotified struct{ DB *DB }

// Update records the errors found (key: network check) and forgets the told ones that
// are gone among forgettable (told ones of the checks that ran); it's the found ones not
// told before.
func (h HealthNotified) Update(found map[string]bool, forgettable func(key string, network bool) bool) ([]string, error) {
	var fresh []string
	err := h.DB.InTx(func(tx *sql.Tx) error {
		fresh = nil
		type told struct {
			key     string
			network bool
		}
		list, err := queryAll(tx, func(rows *sql.Rows) (told, error) {
			var t told
			return t, rows.Scan(&t.key, &t.network)
		}, `SELECT key, network FROM health_notified`)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, t := range list {
			known[t.key] = true
			if _, still := found[t.key]; !still && forgettable(t.key, t.network) {
				if _, err := tx.Exec(`DELETE FROM health_notified WHERE key = ?`, t.key); err != nil {
					return err
				}
			}
		}
		for key, network := range found {
			if known[key] {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO health_notified (key, network) VALUES (?, ?)`, key, network); err != nil {
				return err
			}
			fresh = append(fresh, key)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("health errors told: %w", err)
	}
	return fresh, nil
}
