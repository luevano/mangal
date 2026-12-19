package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// processingProfilesTable (MANGA-102): named processings (core.Processing as JSON) picked
// instead of setting each step; user "" is a global one, else that user's own. Names are
// unique per user (any case); ids are never reused, a manga or download.process.profile
// refers to one by its id.
const processingProfilesTable = `CREATE TABLE processing_profiles (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user       TEXT NOT NULL DEFAULT '',
	name       TEXT NOT NULL COLLATE NOCASE,
	processing TEXT NOT NULL,
	created    INTEGER NOT NULL,
	updated    INTEGER NOT NULL,
	UNIQUE (user, name)
)`

// profilesOwnerless: user NULL is a profile without an owner (their user removed, MANGA-102),
// kept for whoever uses it until a manager gives it to someone; NULLs never clash in the
// UNIQUE. Ids stay never reused (the sequence is carried over).
const profilesOwnerless = `CREATE TABLE processing_profiles_v1 AS SELECT * FROM processing_profiles;
CREATE TABLE processing_profiles_seq AS SELECT seq FROM sqlite_sequence WHERE name = 'processing_profiles';
DROP TABLE processing_profiles;
CREATE TABLE processing_profiles (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user       TEXT DEFAULT '',
	name       TEXT NOT NULL COLLATE NOCASE,
	processing TEXT NOT NULL,
	created    INTEGER NOT NULL,
	updated    INTEGER NOT NULL,
	UNIQUE (user, name)
);
INSERT INTO processing_profiles SELECT id, user, name, processing, created, updated FROM processing_profiles_v1;
DELETE FROM sqlite_sequence WHERE name = 'processing_profiles';
INSERT INTO sqlite_sequence (name, seq) SELECT 'processing_profiles', seq FROM processing_profiles_seq;
DROP TABLE processing_profiles_v1;
DROP TABLE processing_profiles_seq;
UPDATE processing_profiles SET user = NULL WHERE user != '' AND user NOT LIKE 'token:%'
	AND NOT EXISTS (SELECT 1 FROM serve_users WHERE serve_users.name = processing_profiles.user COLLATE NOCASE)`

// profilesTokenOwners: a profile made through a token is its owner's user's; only tokens
// without an owner ever made `token:<name>` ones (an owned token's login is its owner), so
// those have no owner now.
const profilesTokenOwners = `UPDATE processing_profiles SET user = NULL WHERE user LIKE 'token:%'`

var (
	// ErrProfileNotFound is a processing profile that isn't there, ErrProfileExists a
	// name its user (or the global ones) has already.
	ErrProfileNotFound = errors.New("processing profile not found")
	ErrProfileExists   = errors.New("a processing profile has the name")
)

// Profile is a processing profile: Processing is its steps as JSON, User "" for a global
// one (and Ownerless false).
type Profile struct {
	ID         int64
	User       string
	Ownerless  bool
	Name       string
	Processing string
	Created    time.Time
	Updated    time.Time
}

// Profiles are the processing profiles in the data database.
type Profiles struct{ DB *DB }

// Profiles are the processing profiles.
func (s Storage) Profiles() Profiles { return Profiles{DB: s.Data} }

const profileColumns = `id, user, name, processing, created, updated`

func scanProfile(row interface{ Scan(...any) error }) (Profile, error) {
	var p Profile
	var user sql.NullString
	var created, updated int64
	err := row.Scan(&p.ID, &user, &p.Name, &p.Processing, &created, &updated)
	p.User, p.Ownerless = user.String, !user.Valid
	p.Created, p.Updated = time.Unix(created, 0), time.Unix(updated, 0)
	return p, err
}

// ListAll is every profile: the global ones, the users' by user, then those without an
// owner, each by name.
func (p Profiles) ListAll() ([]Profile, error) {
	list, err := queryAll(p.DB, func(rows *sql.Rows) (Profile, error) { return scanProfile(rows) },
		`SELECT `+profileColumns+` FROM processing_profiles ORDER BY user IS NULL, user != '', user, name`)
	if err != nil {
		return nil, fmt.Errorf("processing profiles: %w", err)
	}
	return list, nil
}

// List is the global profiles and the user's, the global ones first, by name.
func (p Profiles) List(user string) ([]Profile, error) {
	list, err := queryAll(p.DB, func(rows *sql.Rows) (Profile, error) { return scanProfile(rows) },
		`SELECT `+profileColumns+` FROM processing_profiles WHERE user = '' OR user = ? ORDER BY user != '', name`, user)
	if err != nil {
		return nil, fmt.Errorf("processing profiles: %w", err)
	}
	return list, nil
}

// Get is the profile with the id, ErrProfileNotFound when there's none.
func (p Profiles) Get(id int64) (Profile, error) {
	out, err := scanProfile(p.DB.QueryRow(`SELECT `+profileColumns+` FROM processing_profiles WHERE id = ?`, id))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return out, fmt.Errorf("processing profile %d: %w", id, ErrProfileNotFound)
	case err != nil:
		return out, fmt.Errorf("processing profile %d: %w", id, err)
	}
	return out, nil
}

// taken is whether another profile of the user has the name.
func (p Profiles) taken(user, name string, id int64) (bool, error) {
	var n int
	err := p.DB.QueryRow(`SELECT count(*) FROM processing_profiles WHERE user = ? AND name = ? AND id != ?`, user, name, id).Scan(&n)
	return n != 0, err
}

// Add adds the profile (its ID and times set), ErrProfileExists when the user has the name.
func (p Profiles) Add(pr Profile) (Profile, error) {
	if taken, err := p.taken(pr.User, pr.Name, 0); err != nil {
		return pr, err
	} else if taken {
		return pr, fmt.Errorf("add processing profile %q: %w", pr.Name, ErrProfileExists)
	}
	now := time.Now()
	res, err := p.DB.Exec(`INSERT INTO processing_profiles (user, name, processing, created, updated) VALUES (?, ?, ?, ?, ?)`,
		pr.User, pr.Name, pr.Processing, now.Unix(), now.Unix())
	if err != nil {
		return pr, fmt.Errorf("add processing profile %q: %w", pr.Name, err)
	}
	if pr.ID, err = res.LastInsertId(); err != nil {
		return pr, err
	}
	return p.Get(pr.ID)
}

// Update sets the profile's name and processing.
func (p Profiles) Update(id int64, name, processing string) (Profile, error) {
	old, err := p.Get(id)
	if err != nil {
		return old, err
	}
	// one without an owner clashes with nobody's
	if taken, err := p.taken(old.User, name, id); err != nil {
		return old, err
	} else if taken && !old.Ownerless {
		return old, fmt.Errorf("rename processing profile %q to %q: %w", old.Name, name, ErrProfileExists)
	}
	if _, err := p.DB.Exec(`UPDATE processing_profiles SET name = ?, processing = ?, updated = ? WHERE id = ?`, name, processing, time.Now().Unix(), id); err != nil {
		return old, fmt.Errorf("update processing profile %d: %w", id, err)
	}
	return p.Get(id)
}

// SetOwner gives the profile to the user, "" makes it global; ErrProfileExists when they
// have one of its name.
func (p Profiles) SetOwner(id int64, user string) (Profile, error) {
	old, err := p.Get(id)
	if err != nil {
		return old, err
	}
	if taken, err := p.taken(user, old.Name, id); err != nil {
		return old, err
	} else if taken {
		whose := "the global ones"
		if user != "" {
			whose = fmt.Sprintf("%q", user)
		}
		return old, fmt.Errorf("give processing profile %q to %s: %w", old.Name, whose, ErrProfileExists)
	}
	if _, err := p.DB.Exec(`UPDATE processing_profiles SET user = ?, updated = ? WHERE id = ?`, user, time.Now().Unix(), id); err != nil {
		return old, fmt.Errorf("give processing profile %d to %q: %w", id, user, err)
	}
	return p.Get(id)
}

// Remove removes the profile.
func (p Profiles) Remove(id int64) error {
	res, err := p.DB.Exec(`DELETE FROM processing_profiles WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("remove processing profile %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("processing profile %d: %w", id, ErrProfileNotFound)
	}
	return nil
}

// MangaProcessing is a library manga with its own processing (JSON).
type MangaProcessing struct {
	ID         int64
	Title      string
	Processing string
}

// MangaProcessings are the library mangas with their own processing, by id.
func (l Library) MangaProcessings() ([]MangaProcessing, error) {
	out, err := queryAll(l.DB, func(rows *sql.Rows) (MangaProcessing, error) {
		var m MangaProcessing
		return m, rows.Scan(&m.ID, &m.Title, &m.Processing)
	}, `SELECT id, title, processing FROM library_mangas WHERE processing != '' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("processings: %w", err)
	}
	return out, nil
}
