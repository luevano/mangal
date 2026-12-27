package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The journal records the file changes of the bulk library operations (rename, merge,
// move, migrate, mark, delete) as they're made, each operation with the snapshot of the
// data database taken before it, so it can be undone: its steps reversed and the
// database restored from the snapshot.
const journalTables = `CREATE TABLE journal (
	id          INTEGER PRIMARY KEY,
	kind        TEXT NOT NULL,
	summary     TEXT NOT NULL,
	started     INTEGER NOT NULL,
	finished    INTEGER NOT NULL DEFAULT 0,
	error       TEXT NOT NULL DEFAULT '',
	snapshot    TEXT NOT NULL,
	fingerprint TEXT NOT NULL DEFAULT '',
	undone      INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE journal_steps (
	op      INTEGER NOT NULL REFERENCES journal (id) ON DELETE CASCADE,
	seq     INTEGER NOT NULL,
	kind    TEXT NOT NULL,
	path    TEXT NOT NULL,
	dest    TEXT NOT NULL DEFAULT '',
	had_old INTEGER NOT NULL DEFAULT 0,
	old     BLOB,
	new     BLOB,
	PRIMARY KEY (op, seq)
) WITHOUT ROWID`

// journalInterfered: why an operation can't be undone cleanly, other changes made while
// it ran (a restore of its snapshot would lose them).
const journalInterfered = `ALTER TABLE journal ADD COLUMN interfered TEXT NOT NULL DEFAULT ''`

// journalSummaryCode: an operation's summary as a code of the wording dictionary and its
// args (JSON), for frontends to say it in their words; older operations have none.
const journalSummaryCode = `ALTER TABLE journal ADD COLUMN summary_code TEXT NOT NULL DEFAULT '';
ALTER TABLE journal ADD COLUMN summary_args TEXT NOT NULL DEFAULT ''`

// journalOrigin: who did an operation (config.Who: the command, "tui", the API's user).
const journalOrigin = `ALTER TABLE journal ADD COLUMN origin TEXT NOT NULL DEFAULT ''`

// keptTables aren't restored from a snapshot: no library operation changes them (but a
// removed manga's dismissed findings go with it, see forgetSubject), and logins, searches
// or dismissed health findings made since are worth more than the old ones.
var keptTables = []string{
	TableTitleBindings, TableAuthTokens, TableAuthHistory, TableSearchHistory,
	"locks", "journal", "journal_steps", "health_ignores", "serve_users", "serve_sessions", "notifications", "health_notified",
	// settings-like, edited directly (as a manga's processing): an undo neither brings back
	// nor is refused by a profile's change
	"processing_profiles",
	// a day's numbers are what they were then, undone or not
	"storage_days",
	// counters that only go up: a restore moves them on (the triggers), never back
	"revisions",
	// facts learnt of the metadata, and the slugs to work out (done by the restore itself)
	"metadata_titles", "library_slugs_dirty",
}

// unfingerprinted are the tables (all columns: nil) and columns that are restored but
// whose changes don't count as the library changing: looked up or worked out again
// anytime (publication statuses and dates, the link picks a dry run finds), they'd refuse every
// undo after a "library ls" or a "library bind" dry run. Hold marks are set like a
// watch's pause, which doesn't count either. A chapter's page format is read from its
// file; a pending processing is the download's state, like a watch's.
var unfingerprinted = map[string][]string{
	"downloads":      {"page_format", "page_format_mtime", "process_pending"},
	"library_mangas": {"status", "status_updated", "start_date", "end_date", "hold", "new_provider", "cover_precedence", "keep_original", "processing", "layout", "volumes_checked", "ahead"},
	// what's set of the volumes outlives an undo (carryOver)
	"chapter_volumes": nil,
	"volume_strays":   nil,
	"volumes":         nil,
	"link_picks":      nil,
	// read again from the folders' .covers/ (core's cover collection)
	"covers": nil,
	// read again from the files anytime (MANGA-102)
	"chapter_info":     nil,
	"chapter_versions": {"info"},
	"revisions":        nil,
	// worked out from the rest (refreshSlugs)
	"library_slugs": nil,
}

// StepKind is what a journal step did.
type StepKind string

const (
	// StepMove moved Path to Dest (a file or a folder).
	StepMove StepKind = "move"
	// StepMkdir created the folder Path.
	StepMkdir StepKind = "mkdir"
	// StepRmdir removed the empty folder Path.
	StepRmdir StepKind = "rmdir"
	// StepWrite wrote the file Path: Old is what it had (nil if it didn't exist), New what
	// was written.
	StepWrite StepKind = "write"
)

// Step is one file change of an operation, recorded before it's made.
type Step struct {
	Kind       StepKind
	Path, Dest string
	Old, New   []byte
}

// Op is a journaled operation.
type Op struct {
	ID      int64
	Kind    string
	Summary string
	// SummaryCode and SummaryArgs are Summary as a code of the wording dictionary, "" when
	// it has none (older operations, those begun with only the English).
	SummaryCode string
	SummaryArgs map[string]string
	Started     time.Time
	// Finished is zero when it never finished (mangal was killed).
	Finished time.Time
	// Error is why it stopped midway, if it did.
	Error string
	// Snapshot is the copy of the data database taken before it.
	Snapshot string
	// Undone is when it was undone, zero if it wasn't.
	Undone time.Time
	// Steps is how many file changes it made.
	Steps int
	// Interfered says what else changed the database while it ran (another process, a
	// download): undoing it would lose that.
	Interfered string
	// Origin is who did it: the command ("mangal library merge"), "tui", the API's user
	// ("api: user david"); empty for older operations.
	Origin string

	fingerprint string
	db          *DB
	seq         int
	since       Mark
}

// Journal is the journal of the library operations, in the data database.
type Journal struct {
	DB *DB
	// Origin is who does the operations begun (Op.Origin).
	Origin string
}

// Journal is the journal of the library operations.
func (s Storage) Journal() Journal {
	return Journal{DB: s.Data}
}

// Begin starts journaling an operation, whose database snapshot is snapshot, taken now.
func (j Journal) Begin(kind, summary, snapshot string) (*Op, error) {
	mark, err := j.DB.Mark()
	if err != nil {
		return nil, fmt.Errorf("journal %s: %w", kind, err)
	}
	return j.BeginAfter(mark, kind, summary, snapshot)
}

// BeginAfter starts journaling an operation, whose database snapshot is snapshot, taken
// after mark: what others write to the database since makes it not cleanly undoable.
func (j Journal) BeginAfter(mark Mark, kind, summary, snapshot string) (*Op, error) {
	op := &Op{Kind: kind, Summary: summary, Started: time.Now(), Snapshot: snapshot, Origin: j.Origin, db: j.DB, since: mark}
	res, err := j.DB.Exec(`INSERT INTO journal (kind, summary, started, snapshot, origin) VALUES (?, ?, ?, ?, ?)`,
		kind, summary, op.Started.UnixMilli(), snapshot, j.Origin)
	if err != nil {
		return nil, fmt.Errorf("journal %s: %w", kind, err)
	}
	if op.ID, err = res.LastInsertId(); err != nil {
		return nil, fmt.Errorf("journal %s: %w", kind, err)
	}
	return op, nil
}

// Record adds the step, before it's made: one made but not recorded couldn't be undone.
// A step that then fails is dropped with Unrecord.
func (o *Op) Record(s Step) error {
	o.seq++
	_, err := o.db.Exec(`INSERT INTO journal_steps (op, seq, kind, path, dest, had_old, old, new) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		o.ID, o.seq, string(s.Kind), s.Path, s.Dest, s.Old != nil, s.Old, s.New)
	if err != nil {
		return fmt.Errorf("journal %s %s: %w", s.Kind, s.Path, err)
	}
	o.Steps++
	return nil
}

// Unrecord drops the last step recorded: it failed, nothing was changed. Left in, it
// could block the undo (e.g. a move whose source was gone is neither here nor there).
func (o *Op) Unrecord() error {
	if o.seq == 0 {
		return nil
	}
	if _, err := o.db.Exec(`DELETE FROM journal_steps WHERE op = ? AND seq = ?`, o.ID, o.seq); err != nil {
		return fmt.Errorf("journal %s: drop step %d: %w", o.Kind, o.seq, err)
	}
	o.seq--
	o.Steps--
	return nil
}

// SetSummary replaces the summary with what was done after all (e.g. without the changes
// that were skipped), Finish stores it.
func (o *Op) SetSummary(summary string) {
	o.Summary, o.SummaryCode, o.SummaryArgs = summary, "", nil
}

// SetSummaryCode sets the summary and its code (SummaryCode), Finish stores them.
func (o *Op) SetSummaryCode(summary, code string, args map[string]string) {
	o.Summary, o.SummaryCode, o.SummaryArgs = summary, code, args
}

// Finish ends the operation, opErr is why it stopped (nil when it's done). It records
// what the database looks like now (an undo checks nothing changed since) and the summary.
func (o *Op) Finish(opErr error) error {
	sum, err := fingerprint(o.db)
	if err != nil {
		return fmt.Errorf("journal %s: %w", o.Kind, err)
	}
	interfered, err := o.db.writtenSince(o.since)
	if err != nil {
		return fmt.Errorf("journal %s: %w", o.Kind, err)
	}
	msg := ""
	if opErr != nil {
		msg = opErr.Error()
	}
	args := ""
	if len(o.SummaryArgs) != 0 {
		data, err := json.Marshal(o.SummaryArgs)
		if err != nil {
			return fmt.Errorf("journal %s: %w", o.Kind, err)
		}
		args = string(data)
	}
	o.Finished, o.Error, o.fingerprint, o.Interfered = time.Now(), msg, sum, interfered
	_, err = o.db.Exec(`UPDATE journal SET finished = ?, error = ?, fingerprint = ?, summary = ?, summary_code = ?, summary_args = ?, interfered = ? WHERE id = ?`,
		o.Finished.UnixMilli(), msg, sum, o.Summary, o.SummaryCode, args, interfered, o.ID)
	if err != nil {
		return fmt.Errorf("journal %s: %w", o.Kind, err)
	}
	return nil
}

const opColumns = `id, kind, summary, started, finished, error, snapshot, fingerprint, undone,
	(SELECT count(*) FROM journal_steps WHERE op = journal.id), interfered, origin, summary_code, summary_args`

func scanOp(rows *sql.Rows) (Op, error) {
	var op Op
	var started, finished, undone int64
	var args string
	err := rows.Scan(&op.ID, &op.Kind, &op.Summary, &started, &finished, &op.Error, &op.Snapshot, &op.fingerprint, &undone, &op.Steps, &op.Interfered, &op.Origin, &op.SummaryCode, &args)
	if err == nil && args != "" {
		// a summary whose args don't read is said in English
		if json.Unmarshal([]byte(args), &op.SummaryArgs) != nil {
			op.SummaryCode, op.SummaryArgs = "", nil
		}
	}
	op.Started = time.UnixMilli(started)
	if finished != 0 {
		op.Finished = time.UnixMilli(finished)
	}
	if undone != 0 {
		op.Undone = time.UnixMilli(undone)
	}
	return op, err
}

// Ops are the journaled operations, newest first, at most limit (0 for all).
func (j Journal) Ops(limit int) ([]Op, error) {
	query := `SELECT ` + opColumns + ` FROM journal ORDER BY id DESC`
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}
	return queryAll(j.DB, scanOp, query)
}

// MoveInto is a file an operation moved into a folder.
type MoveInto struct {
	Op   int64
	Dest string
}

// MovesInto are the operations' moves to paths starting with prefix, oldest first.
func (j Journal) MovesInto(prefix string) ([]MoveInto, error) {
	return queryAll(j.DB, func(rows *sql.Rows) (m MoveInto, err error) { return m, rows.Scan(&m.Op, &m.Dest) },
		`SELECT op, dest FROM journal_steps WHERE kind = 'move' AND substr(dest, 1, length(?1)) = ?1 ORDER BY op, seq`, prefix)
}

// OpState is what can change of a journaled operation.
type OpState struct{ Finished, Undone bool }

// OpStates are the states of every operation. No steps or summaries: it stays cheap with
// a long journal.
func (j Journal) OpStates() (map[int64]OpState, error) {
	rows, err := j.DB.Query(`SELECT id, finished != 0, undone != 0 FROM journal`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := map[int64]OpState{}
	for rows.Next() {
		var id int64
		var st OpState
		if err := rows.Scan(&id, &st.Finished, &st.Undone); err != nil {
			return nil, err
		}
		states[id] = st
	}
	return states, rows.Err()
}

// Op is the operation with the id.
func (j Journal) Op(id int64) (Op, bool, error) {
	ops, err := queryAll(j.DB, scanOp, `SELECT `+opColumns+` FROM journal WHERE id = ?`, id)
	if err != nil || len(ops) == 0 {
		return Op{}, false, err
	}
	return ops[0], true, nil
}

// Last is the newest operation not undone yet.
func (j Journal) Last() (Op, bool, error) {
	ops, err := queryAll(j.DB, scanOp, `SELECT `+opColumns+` FROM journal WHERE undone = 0 ORDER BY id DESC LIMIT 1`)
	if err != nil || len(ops) == 0 {
		return Op{}, false, err
	}
	return ops[0], true, nil
}

// Newer are the operations after op not undone yet, newest first.
func (j Journal) Newer(op Op) ([]Op, error) {
	return queryAll(j.DB, scanOp, `SELECT `+opColumns+` FROM journal WHERE id > ? AND undone = 0 ORDER BY id DESC`, op.ID)
}

// Steps are the steps of the operation, in the order they were made.
func (j Journal) Steps(op Op) ([]Step, error) {
	return queryAll(j.DB, func(rows *sql.Rows) (Step, error) {
		var s Step
		var hadOld bool
		err := rows.Scan(&s.Kind, &s.Path, &s.Dest, &hadOld, &s.Old, &s.New)
		if hadOld && s.Old == nil {
			s.Old = []byte{}
		}
		return s, err
	}, `SELECT kind, path, dest, had_old, old, new FROM journal_steps WHERE op = ? ORDER BY seq`, op.ID)
}

// Forget drops the operations whose snapshot is one of these (deleted).
func (j Journal) Forget(snapshots []string) error {
	if len(snapshots) == 0 {
		return nil
	}
	return j.DB.InTx(func(tx *sql.Tx) error {
		for _, s := range snapshots {
			if _, err := tx.Exec(`DELETE FROM journal WHERE snapshot = ?`, s); err != nil {
				return fmt.Errorf("forget the operations of %s: %w", s, err)
			}
		}
		return nil
	})
}

// ErrNotFinished is an operation that never finished: what the database had at its end
// is unknown.
var ErrNotFinished = errors.New("the operation never finished (mangal was killed?), what changed since can't be told")

// Changed are the tables a restore of the operation's snapshot would change besides
// what the operation itself did: changed since it finished (downloads, reads, watch
// checks, other operations).
func (j Journal) Changed(op Op) ([]string, error) {
	return changed(j.DB, op)
}

func changed(q querier, op Op) ([]string, error) {
	if op.fingerprint == "" {
		return nil, ErrNotFinished
	}
	var then map[string]string
	if err := json.Unmarshal([]byte(op.fingerprint), &then); err != nil {
		return nil, fmt.Errorf("fingerprint of operation %d: %w", op.ID, err)
	}
	_, v2 := then[fingerprintVersion]
	sum, err := fingerprintOf(q, v2)
	if err != nil {
		return nil, err
	}
	var now map[string]string
	if err := json.Unmarshal([]byte(sum), &now); err != nil {
		return nil, err
	}
	var changed []string
	for table, h := range now {
		if then[table] != h {
			changed = append(changed, table)
		}
	}
	for table := range then {
		if _, ok := now[table]; !ok {
			changed = append(changed, table)
		}
	}
	slices.Sort(changed)
	return changed, nil
}

// Restore puts the tables back as they were in the operation's snapshot (all but
// keptTables) and marks it undone, in one transaction. It's refused when newer
// operations aren't undone, and unless force when the database changed since the
// operation finished, others changed it while it ran or it never finished: checked again
// inside the transaction, things may have changed since the undo was planned.
func (j Journal) Restore(op Op, force bool) error {
	if _, err := os.Stat(op.Snapshot); err != nil {
		return fmt.Errorf("snapshot of operation %d: %w", op.ID, err)
	}
	ctx := context.Background()
	conn, err := j.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS snap`, op.Snapshot); err != nil {
		return fmt.Errorf("open snapshot %s: %w", op.Snapshot, err)
	}
	defer func() { _, _ = conn.ExecContext(ctx, `DETACH DATABASE snap`) }()

	var then, now int
	if err := conn.QueryRowContext(ctx, `PRAGMA snap.user_version`).Scan(&then); err != nil {
		return fmt.Errorf("read snapshot %s: %w", op.Snapshot, err)
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA main.user_version`).Scan(&now); err != nil {
		return err
	}
	if then != now {
		return fmt.Errorf("snapshot %s has schema version %d, the database %d (another mangal version made it)", op.Snapshot, then, now)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := restoreRefusal(tx, op, force); err != nil {
		return err
	}
	// deleting cascades only into tables that are restored too
	if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	tables, err := restorable(tx, "main")
	if err != nil {
		return err
	}
	snapTables, err := restorable(tx, "snap")
	if err != nil {
		return fmt.Errorf("read snapshot %s: %w", op.Snapshot, err)
	}
	if !slices.Equal(tables, snapTables) {
		return fmt.Errorf("snapshot %s has other tables than the database", op.Snapshot)
	}
	for _, q := range carryOver {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}
	for _, t := range tables {
		if _, err := tx.Exec(`DELETE FROM main.` + quote(t)); err != nil {
			return fmt.Errorf("restore %s: %w", t, err)
		}
	}
	for _, t := range tables {
		cols, err := columns(tx, t)
		if err != nil {
			return fmt.Errorf("restore %s: %w", t, err)
		}
		list := strings.Join(cols, ", ")
		if _, err := tx.Exec(`INSERT INTO main.` + quote(t) + ` (` + list + `) SELECT ` + list + ` FROM snap.` + quote(t)); err != nil {
			return fmt.Errorf("restore %s: %w", t, err)
		}
	}
	for _, q := range carryBack {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}
	if _, err := tx.Exec(`UPDATE journal SET undone = ? WHERE id = ?`, time.Now().UnixMilli(), op.ID); err != nil {
		return err
	}
	// the restored rows' triggers marked their mangas, the titles learnt since count
	if err := refreshSlugs(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// restoreRefusal is why the operation's snapshot can't be restored now, nil if it can.
func restoreRefusal(tx *sql.Tx, op Op, force bool) error {
	var newer int
	if err := tx.QueryRow(`SELECT count(*) FROM journal WHERE id > ? AND undone = 0`, op.ID).Scan(&newer); err != nil {
		return err
	}
	if newer != 0 {
		return fmt.Errorf("%d operations made after it aren't undone: undo them first", newer)
	}
	if force {
		return nil
	}
	var undone int64
	var interfered string
	if err := tx.QueryRow(`SELECT undone, interfered FROM journal WHERE id = ?`, op.ID).Scan(&undone, &interfered); err != nil {
		return fmt.Errorf("operation %d: %w", op.ID, err)
	}
	if undone != 0 {
		return fmt.Errorf("operation %d was undone already", op.ID)
	}
	if interfered != "" {
		return errors.New(interfered + ": restoring the snapshot loses that")
	}
	changed, err := changed(tx, op)
	if err != nil {
		return err
	}
	if len(changed) != 0 {
		return fmt.Errorf("the library changed since (%s): restoring the snapshot loses those changes", strings.Join(changed, ", "))
	}
	return nil
}

// MarkUndone marks the operation undone without restoring the database.
func (j Journal) MarkUndone(op Op) error {
	_, err := j.DB.Exec(`UPDATE journal SET undone = ? WHERE id = ?`, time.Now().UnixMilli(), op.ID)
	return err
}

func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// restorable are the tables of the schema a snapshot restores, sorted.
func restorable(q querier, schema string) ([]string, error) {
	names, err := queryAll(q, func(rows *sql.Rows) (string, error) {
		var name string
		return name, rows.Scan(&name)
	}, `SELECT name FROM `+schema+`.sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(names, func(n string) bool { return slices.Contains(keptTables, n) }), nil
}

func columns(q querier, table string) ([]string, error) {
	cols, err := queryAll(q, func(rows *sql.Rows) (string, error) {
		var name string
		return name, rows.Scan(&name)
	}, `SELECT name FROM pragma_table_info(?, 'main') ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	for i, c := range cols {
		cols[i] = quote(c)
	}
	return cols, nil
}

// fingerprintVersion is in the fingerprints since unfingerprinted, the older ones hash
// every column.
const fingerprintVersion = "_v2"

// fingerprint is a hash per restorable table of its rows, as JSON (but unfingerprinted).
func fingerprint(q querier) (string, error) {
	return fingerprintOf(q, true)
}

func fingerprintOf(q querier, v2 bool) (string, error) {
	tables, err := restorable(q, "main")
	if err != nil {
		return "", err
	}
	sums := map[string]string{}
	if v2 {
		sums[fingerprintVersion] = ""
	}
	for _, t := range tables {
		skip, ok := unfingerprinted[t]
		if !v2 {
			skip, ok = nil, false
		}
		if ok && skip == nil {
			continue
		}
		if sums[t], err = tableSum(q, t, skip); err != nil {
			return "", err
		}
	}
	data, err := json.Marshal(sums)
	return string(data), err
}

// tableSum is a hash of the table's rows, but the columns skip.
func tableSum(q querier, t string, skip []string) (string, error) {
	all, err := columns(q, t)
	if err != nil {
		return "", err
	}
	cols := slices.DeleteFunc(all, func(c string) bool {
		return slices.ContainsFunc(skip, func(s string) bool { return quote(s) == c })
	})
	order := make([]string, len(cols))
	for i := range cols {
		order[i] = fmt.Sprint(i + 1)
	}
	rows, err := q.Query(`SELECT ` + strings.Join(cols, ", ") + ` FROM main.` + quote(t) + ` ORDER BY ` + strings.Join(order, ", "))
	if err != nil {
		return "", fmt.Errorf("fingerprint %s: %w", t, err)
	}
	defer rows.Close()
	h := sha256.New()
	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return "", fmt.Errorf("fingerprint %s: %w", t, err)
		}
		for _, v := range values {
			fmt.Fprintf(h, "%T:%v\x00", v, v)
		}
		h.Write([]byte{'\n'})
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("fingerprint %s: %w", t, err)
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

// Fingerprint is a hash of the rows of the tables, as an operation's fingerprint counts
// them (publication statuses and link picks don't): it changes when they do. A plan of a
// change is stale once the fingerprint of the tables it read changed.
func (db *DB) Fingerprint(tables ...string) (string, error) {
	h := sha256.New()
	for _, t := range slices.Sorted(slices.Values(tables)) {
		skip, ok := unfingerprinted[t]
		if ok && skip == nil {
			continue
		}
		sum, err := tableSum(db, t, skip)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s=%s\n", t, sum)
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

// SnapshotPrefix starts the names of the snapshots: mangal-<time>-<operation>.sqlite.
const SnapshotPrefix = "mangal-"

// Snapshot copies the database into dir as mangal-<YYYYMMDD-HHMMSS>-<name>.sqlite (UTC)
// (VACUUM INTO: a consistent copy, with what's still in the WAL, while other processes
// use it), only readable by the user.
func (db *DB) Snapshot(dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("snapshot: %w", err)
	}
	path, err := newSnapshotFile(dir, name)
	if err != nil {
		return "", fmt.Errorf("snapshot: %w", err)
	}
	if _, err := db.Exec(`VACUUM INTO ?`, path); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("snapshot %s: %w", path, err)
	}
	if err := stripSecrets(path); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("snapshot %s: %w", path, err)
	}
	return path, nil
}

// newSnapshotFile creates dir/mangal-<YYYYMMDD-HHMMSS>-<name>.sqlite (UTC) empty, only
// readable by the user, numbered when one was made in the same second: VACUUM INTO needs
// a missing or empty file.
func newSnapshotFile(dir, name string) (string, error) {
	// UTC: local names would sort wrong over a DST change
	base := filepath.Join(dir, SnapshotPrefix+time.Now().UTC().Format("20060102-150405")+"-"+name)
	path := base + ".sqlite"
	for i := 2; ; i++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return path, f.Close()
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		path = fmt.Sprintf("%s-%d.sqlite", base, i)
	}
}

// secretTables are emptied in the snapshots: a restore keeps them (keptTables), an old
// login or secret would only outlive its logout or rotation there.
var secretTables = []string{TableAuthTokens, TableAuthHistory, "serve_users", "serve_sessions"}

// stripSecrets empties the secretTables of the snapshot, overwriting their pages.
func stripSecrets(path string) error {
	snap, err := sql.Open("sqlite", "file:"+escapeURIPath(path)+"?_pragma=secure_delete(1)")
	if err != nil {
		return err
	}
	defer snap.Close()
	snap.SetMaxOpenConns(1)
	for _, t := range secretTables {
		if _, err := snap.Exec(`DELETE FROM ` + quote(t)); err != nil {
			return fmt.Errorf("empty %s: %w", t, err)
		}
	}
	// what was freed leaves the file
	if _, err := snap.Exec(`VACUUM`); err != nil {
		return err
	}
	return snap.Close()
}

// Snapshots are the snapshots in dir, oldest first.
func Snapshots(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	type snap struct {
		path string
		mod  time.Time
	}
	var snaps []snap
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, SnapshotPrefix) || filepath.Ext(name) != ".sqlite" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		snaps = append(snaps, snap{filepath.Join(dir, name), info.ModTime()})
	}
	// the names sort by time, but one made in the same second has a number
	stamp := func(path string) string {
		name := filepath.Base(path)
		return name[:min(len(name), len(SnapshotPrefix)+len("20060102-150405"))]
	}
	slices.SortStableFunc(snaps, func(a, b snap) int {
		if c := strings.Compare(stamp(a.path), stamp(b.path)); c != 0 {
			return c
		}
		return a.mod.Compare(b.mod)
	})
	paths := make([]string, len(snaps))
	for i, s := range snaps {
		paths[i] = s.path
	}
	return paths, nil
}

// PruneSnapshots deletes the oldest snapshots in dir past keep (at least 1), it returns
// the ones deleted.
func PruneSnapshots(dir string, keep int) ([]string, error) {
	keep = max(keep, 1)
	snaps, err := Snapshots(dir)
	if err != nil || len(snaps) <= keep {
		return nil, err
	}
	var removed []string
	for _, s := range snaps[:len(snaps)-keep] {
		if err := os.Remove(s); err != nil {
			return removed, err
		}
		removed = append(removed, s)
	}
	return removed, nil
}
