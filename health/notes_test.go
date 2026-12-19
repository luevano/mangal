package health

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/i18n"
)

// TestNoteCodes walks every note and message code the checks set: each has its wording in
// i18n/en.json, and every health.note, health.message and health.detail in it is used.
func TestNoteCodes(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	used := map[string]bool{}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, _ := strconv.Unquote(lit.Value); healthCode(s) {
					used[s] = true
					if !i18n.Has(s) {
						t.Errorf("%s: %s isn't in en.json", fset.Position(lit.Pos()), s)
					}
				}
			}
			return true
		})
	}
	if len(used) == 0 {
		t.Fatal("no note codes found")
	}
	for _, id := range i18n.IDs() {
		if healthCode(id) && !used[id] {
			t.Errorf("%s in en.json isn't used", id)
		}
	}
}

func healthCode(s string) bool {
	return strings.HasPrefix(s, "health.note.") || strings.HasPrefix(s, "health.message.") || strings.HasPrefix(s, "health.detail.")
}

func TestMessageText(t *testing.T) {
	f := Finding{MessageCode: "health.message.chapters_missing", MessageArgs: map[string]string{"n": "1", "chapters": "3"}}
	if got := f.MessageText(); got != "1 chapter missing: 3" {
		t.Errorf("got %q", got)
	}
	f.MessageArgs["n"] = "2"
	if got := f.MessageText(); got != "2 chapters missing: 3" {
		t.Errorf("got %q", got)
	}
	if got := (Finding{Message: "plain"}).MessageText(); got != "plain" {
		t.Errorf("got %q", got)
	}
}

func TestNoteText(t *testing.T) {
	f := Fix{NoteCode: "health.note.watched_twice", NoteArgs: map[string]string{"watch": "4"}}
	if got := f.NoteText(); got != "keep watch 4, pause or stop the others" {
		t.Errorf("got %q", got)
	}
	if got := (Fix{Note: "plain"}).NoteText(); got != "plain" {
		t.Errorf("got %q", got)
	}
}

// TestStepLabels: every action kind has its step label (the web UI's), but those sharing
// another kind's label and delete (a file deleted by hand: no page for it).
func TestStepLabels(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "health.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	shared := map[string]bool{ActionPick: true, ActionCheckIDs: true, ActionEmptyTrash: true, ActionDelete: true}
	n := 0
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			if !strings.HasPrefix(v.Names[0].Name, "Action") || len(v.Values) != 1 {
				continue
			}
			kind, _ := strconv.Unquote(v.Values[0].(*ast.BasicLit).Value)
			n++
			if id := "health.step." + strings.ReplaceAll(kind, "-", "_"); !shared[kind] && !i18n.Has(id) {
				t.Errorf("%s isn't in en.json", id)
			}
		}
	}
	if n < 20 {
		t.Fatalf("found %d action kinds", n)
	}
}
