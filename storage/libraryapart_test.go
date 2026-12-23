package storage

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// dumpRows are every row of the tables, by table.
func dumpRows(t *testing.T, db *DB, tables ...string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, table := range tables {
		rows, err := db.Query(`SELECT * FROM ` + table + ` ORDER BY 1, 2`)
		if err != nil {
			t.Fatal(err)
		}
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			values, ptrs := make([]any, len(cols)), make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			var row []string
			for i, c := range cols {
				// the new column, not in the old rows
				if c != "apart" {
					row = append(row, fmt.Sprintf("%s=%v", c, values[i]))
				}
			}
			out[table] = append(out[table], strings.Join(row, " "))
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// apartMigration is libraryApart's index, the last one when written.
const apartMigration = 70

// the rebuild of library_chapters keeps every row: downloads cascade on its delete
func TestMigrateLibraryApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	before := apartMigration
	old, err := Open(path, dataMigrations[:before])
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO library_mangas (id, title, parent, dir) VALUES (1, 'M', '/lib', 'M')`,
		`INSERT INTO library_chapters (id, manga, number, volume, name) VALUES (7, 1, 1, 1, 'One'), (9, 1, 2, 0, '')`,
		`INSERT INTO downloads (path, chapter_id, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, format, pages, downloaded) VALUES
			('/lib/M/1.cbz', 7, 'p', 'm', 'M', 1, 1, 'One', '', 'CBZ', 2, 1),
			('/lib/M/1.pdf', 7, 'p', 'm', 'M', 1, 1, 'One', '', 'PDF', 2, 2),
			('/lib/M/2.cbz', 9, 'p', 'm', 'M', 0, 2, '', '', 'CBZ', 2, 3)`,
		`INSERT INTO chapter_versions (download, kind, format, created, active) VALUES ('/lib/M/1.cbz', 'original', 'CBZ', 1, 1)`,
		`INSERT INTO chapter_info (download, info) VALUES ('/lib/M/2.cbz', '{}')`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatalf("%s: %s", q, err)
		}
	}
	tables := []string{"library_mangas", "library_chapters", "downloads", "chapter_versions", "chapter_info"}
	want := dumpRows(t, old, tables...)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path, dataMigrations[:before+1])
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got := dumpRows(t, db, tables...)
	for _, table := range tables {
		if !slices.Equal(got[table], want[table]) {
			t.Errorf("%s:\n got %q\nwant %q", table, got[table], want[table])
		}
	}
	// still tied: deleting a chapter takes its downloads, and two chapters may share a number
	if _, err := db.Exec(`INSERT INTO library_chapters (manga, number, volume, apart) VALUES (1, 1, 2, 2); DELETE FROM library_chapters WHERE id = 7`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM downloads`).Scan(&n); err != nil || n != 1 {
		t.Errorf("downloads after the chapter's delete: %d %v", n, err)
	}
	if rows, err := db.Query(`PRAGMA foreign_key_check`); err != nil || rows.Next() {
		t.Errorf("foreign keys: %v", err)
	} else {
		_ = rows.Close()
	}
}
