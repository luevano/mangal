package library

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
)

var labelAreas = []string{"library.status.", "library.hold_label.", "library.chapters_label.", "library.mark."}

func labelCode(s string) bool {
	for _, a := range labelAreas {
		if strings.HasPrefix(s, a) {
			return true
		}
	}
	return false
}

// TestLabelCodes walks the label codes library sets (literals, every status and hold
// mark): each is in en.json, and every one there is used.
func TestLabelCodes(t *testing.T) {
	used := map[string]bool{}
	for _, st := range []string{storage.PublicationReleasing, storage.PublicationFinished, storage.PublicationHiatus, storage.PublicationCancelled, storage.PublicationNotYetReleased} {
		if StatusCode(st) == "" {
			t.Errorf("status %s has no code", st)
		}
		used[StatusCode(st)] = true
	}
	for _, h := range storage.HoldMarks {
		if HoldCode(h) == "" {
			t.Errorf("hold %s has no code", h)
		}
		used[HoldCode(h)] = true
	}
	files, _ := filepath.Glob("*.go")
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
				if s, _ := strconv.Unquote(lit.Value); labelCode(s) && !strings.HasSuffix(s, ".") {
					used[s] = true
					if !i18n.Has(s) {
						t.Errorf("%s: %s isn't in en.json", fset.Position(lit.Pos()), s)
					}
				}
			}
			return true
		})
	}
	for _, id := range i18n.IDs() {
		if labelCode(id) && !used[id] {
			t.Errorf("%s in en.json isn't used", id)
		}
	}
}

func TestLabelsEnglish(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{StatusLabel(storage.PublicationNotYetReleased), "not yet released"},
		{StatusLabel("odd_one"), "odd one"},
		{HoldLabel(storage.HoldEnded), "on hold: ended"},
		{ChaptersLabel("117"), "chapter 117"},
		{ChaptersLabel("1-79, 117"), "chapters 1-79, 117"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestEvidenceCodes(t *testing.T) {
	for _, e := range []MarkEvidence{MarkedFromSource, MarkedFromDir, MarkedFromIDs, MarkedIDs} {
		if got := i18n.T(e.Code(), nil); got != string(e) {
			t.Errorf("%s: got %q", e.Code(), got)
		}
	}
}
