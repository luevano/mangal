package core

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
)

// Notifications are the ctx's user's notifications: the results of what they did (a change
// applied or failed, a job they started), and the server's (a watch's new chapters, its
// own jobs), the last storage.NotificationsKept. Core keeps them, the frontends only show
// them.
type Notifications interface {
	// List is the notifications the filter picks, newest first.
	List(ctx context.Context, f storage.NotificationsFilter) ([]storage.Notification, error)
	// Unread is how many are unread.
	Unread(ctx context.Context) (int, error)
	// Mark marks the ones picked read (or unread), and is how many changed.
	Mark(ctx context.Context, pick NotificationsPick, read bool) (int, error)
	// Clear removes the ones picked, and is how many.
	Clear(ctx context.Context, pick NotificationsPick) (int, error)
}

// NotificationsPick are the notifications an action is on: the ids, or All.
type NotificationsPick struct {
	IDs []int64 `json:"ids,omitempty"`
	All bool    `json:"all,omitempty"`
}

// ids are the pick's ids for storage, nil for all; an empty pick is invalid (never all).
func (p NotificationsPick) ids() ([]int64, error) {
	if p.All {
		return nil, nil
	}
	if len(p.IDs) == 0 {
		return nil, invalid("no notifications picked: ids, or all")
	}
	return p.IDs, nil
}

// RequestUser is the login whose request ctx is (WithHistoryUser), "" for none.
func RequestUser(ctx context.Context) string {
	user, _ := ctx.Value(historyUserKey{}).(string)
	return user
}

// user is whose notifications ctx's are: the request's login, else this machine's user
// (as cache.LocalUser, over the env's data).
func (c *Core) user(ctx context.Context) string {
	if user := RequestUser(ctx); user != "" {
		return user
	}
	if user := config.Auth.User.Get(); user != "" {
		return user
	}
	if admin, err := c.env.Storage.Users().FirstAdmin(); err == nil && admin != "" {
		return admin
	}
	return storage.DefaultUser
}

// notify keeps a notification of ctx's work: the request's user's, the server's own for
// the managers (Env.Server, no login), else this machine's user's.
func (c *Core) notify(ctx context.Context, about storage.Subject, category, level, text string) {
	c.notifyAbout(RequestUser(ctx), about, category, level, text)
}

// notifyUser keeps a notification for user, "" for whoever runs this: the managers on a
// server, else this machine's user.
func (c *Core) notifyUser(user, category, level, text string) {
	c.notifyAbout(user, storage.Subject{}, category, level, text)
}

// notifyAbout is notifyUser of a notification about the subject.
func (c *Core) notifyAbout(user string, about storage.Subject, category, level, text string) {
	var err error
	switch {
	case user == "" && c.env.Server:
		err = storage.NotifyUsersAbout(c.env.Storage.Data, about, storage.AudienceManagers, category, level, text, c.env.Now())
	default:
		if user == "" {
			user = c.user(context.Background())
		}
		_, err = c.notifications(user).AddAbout(about, category, level, text, c.env.Now())
	}
	if err != nil {
		log.Warn("%s", err)
	}
}

func (c *Core) notifications(user string) storage.Notifications {
	return storage.Notifications{DB: c.env.Storage.Data, User: user}
}

// notifyApplied keeps the result of a change applied: done, or why it failed (not a plan
// that changed, nothing to do or a bad request: the caller is told those at once).
func (c *Core) notifyApplied(ctx context.Context, kind Kind, res OpResult, err error) {
	text := res.Summary
	if text == "" {
		text = string(kind)
	}
	op := res.OpID
	if undo, ok := res.Detail.(UndoDone); ok {
		// an undo isn't an operation of its own: it's about the one undone
		op = undo.Plan.Op.ID
	}
	var about storage.Subject
	if op != 0 {
		about = storage.Subject{Kind: storage.SubjectOp, ID: strconv.FormatInt(op, 10)}
	}
	switch {
	case err == nil:
		c.notify(ctx, about, storage.CategoryChange, storage.LevelSuccess, capitalize(text))
	case errors.Is(err, ErrPlanChanged), errors.Is(err, ErrNothingToDo), errors.Is(err, ErrInvalid), errors.Is(err, context.Canceled):
	default:
		c.notify(ctx, about, storage.CategoryChange, storage.LevelError, capitalize(text)+": "+err.Error())
	}
}

// NotifyJobs keeps a notification of each job of m that ends, through c: a job someone
// started (jobs.Job.User) is theirs; the rest are this machine's user's, or on a server
// (Env.Server) its own, for the managers: only failures and what found something.
// Cancelled jobs and downloads for reading aren't notified.
func NotifyJobs(m *jobs.Manager, c *Core) {
	m.SetNotify(func(j jobs.Job) {
		level, text := JobNotice(j)
		own := j.User == "" && c.env.Server
		if text == "" || own && level != storage.LevelError && len(j.Lines) == 0 {
			return
		}
		c.notifyAbout(j.User, c.jobSubject(j), JobCategory(j.Kind), level, text)
	})
}

// jobSubject is what a job's notification is about: a download's manga (the library's,
// else the provider's), else the job.
func (c *Core) jobSubject(j jobs.Job) storage.Subject {
	if j.Kind != jobs.KindDownload || j.MangaID == "" || len(j.Providers) == 0 {
		return storage.Subject{Kind: storage.SubjectJob, ID: strconv.FormatInt(j.ID, 10), Of: j.Kind.String()}
	}
	if m, ok, err := c.env.Storage.Library().MangaBySource(j.Providers[0], j.MangaID); err == nil && ok {
		return mangaSubject(m.ID)
	}
	return storage.Subject{Kind: storage.SubjectProviderManga, ID: j.MangaID, Of: j.Providers[0]}
}

func mangaSubject(id int64) storage.Subject {
	return storage.Subject{Kind: storage.SubjectManga, ID: strconv.FormatInt(id, 10)}
}

// JobCategory is the notifications' category of a kind of job.
func JobCategory(kind jobs.Kind) string {
	switch kind {
	case jobs.KindDownload:
		return storage.CategoryDownload
	case jobs.KindCheck:
		return storage.CategoryWatch
	case jobs.KindHealth:
		return storage.CategoryHealth
	}
	return storage.CategoryJob
}

// notifyHealth tells the managers (admins for the global checks: settings, logins,
// providers) the report's error findings the first time they're found; one gone from a
// run that checked it is told again when it's back. Warnings aren't told: the health page
// has them.
func (c *Core) notifyHealth(opts health.Options, report health.Report) {
	found := map[string]bool{}
	byKey := map[string]health.Finding{}
	for _, f := range report.Findings {
		if f.Severity == health.Error && !f.Dismissed {
			found[f.Key], byKey[f.Key] = f.Network, f
		}
	}
	// a run of some checks only forgets nothing; an offline one keeps the network checks'
	fresh, err := storage.HealthNotified{DB: c.env.Storage.Data}.Update(found, func(_ string, network bool) bool {
		return len(opts.Only) == 0 && (opts.Network || !network)
	})
	if err != nil {
		log.Warn("%s", err)
		return
	}
	for _, key := range fresh {
		f := byKey[key]
		audience := storage.AudienceManagers
		if f.Category == health.Global {
			audience = storage.AudienceAdmins
		}
		about := storage.Subject{Kind: storage.SubjectHealth, ID: key}
		if err := storage.NotifyUsersAbout(c.env.Storage.Data, about, audience, storage.CategoryHealth, storage.LevelError, f.Check+": "+f.Message, c.env.Now()); err != nil {
			log.Warn("%s", err)
		}
	}
}

// JobNotice is the level and text of a job that ended, "" for none.
func JobNotice(j jobs.Job) (level, text string) {
	switch {
	case j.Read || j.Status == jobs.Cancelled:
		return "", ""
	case j.Status == jobs.Failed:
		msg := "failed"
		if j.Err != nil {
			msg = j.Err.Error()
		}
		return storage.LevelError, capitalize(j.Title) + ": " + msg
	case j.Status != jobs.Done:
		return "", ""
	case j.Kind == jobs.KindDownload:
		return storage.LevelSuccess, withMessage("Downloaded "+j.Title, j.Message)
	case j.Kind == jobs.KindCheck && j.Message != "":
		return storage.LevelInfo, capitalize(j.Message)
	}
	return storage.LevelInfo, withMessage(capitalize(j.Title), j.Message)
}

func withMessage(text, message string) string {
	if message == "" {
		return text
	}
	return text + ": " + message
}

type localNotifications struct {
	core *Core
}

func (n *localNotifications) of(ctx context.Context) storage.Notifications {
	return n.core.notifications(n.core.user(ctx))
}

func (n *localNotifications) List(ctx context.Context, f storage.NotificationsFilter) ([]storage.Notification, error) {
	list, err := n.of(ctx).List(f)
	// a job's gone once its manager forgot it (the last 50, or a restart)
	if m := n.core.jobs.Load(); m != nil {
		for i, x := range list {
			if x.Subject.Kind == storage.SubjectJob {
				id, _ := strconv.ParseInt(x.Subject.ID, 10, 64)
				// ids start over with the process: a newer job of the id isn't it
				j, ok := m.Get(id)
				list[i].Gone = !ok || j.Added.Truncate(time.Millisecond).After(x.At)
			}
		}
	}
	return list, err
}

func (n *localNotifications) Unread(ctx context.Context) (int, error) {
	return n.of(ctx).Unread()
}

func (n *localNotifications) Mark(ctx context.Context, pick NotificationsPick, read bool) (int, error) {
	ids, err := pick.ids()
	if err != nil {
		return 0, err
	}
	return n.of(ctx).Mark(ids, read)
}

func (n *localNotifications) Clear(ctx context.Context, pick NotificationsPick) (int, error) {
	ids, err := pick.ids()
	if err != nil {
		return 0, err
	}
	return n.of(ctx).Clear(ids)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
