package watch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/i18n"
)

// TestWatchCodes walks the watches.* codes the watch layer sets: each is in en.json, and
// every watches.issue/note/relink one there is used.
func TestWatchCodes(t *testing.T) {
	area := func(s string) bool {
		return strings.HasPrefix(s, "watches.issue.") || strings.HasPrefix(s, "watches.note.") || strings.HasPrefix(s, "watches.relink.")
	}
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
				if s, _ := strconv.Unquote(lit.Value); area(s) {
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
		if area(id) && !used[id] {
			t.Errorf("%s in en.json isn't used", id)
		}
	}
}

func TestRelinkReasonMsg(t *testing.T) {
	for _, reason := range []string{relinkPlaceholder, relinkByHand, fmt.Sprintf(relinkNotFound, `a "b"`, "mangadex")} {
		m := RelinkReasonMsg(reason)
		if m.Code == "" || m.String() != reason {
			t.Errorf("%q: %+v renders %q", reason, m, m.String())
		}
	}
	if m := RelinkReasonMsg("the provider lists no chapters (library 1-5)"); m.Code != "" {
		t.Errorf("a coverage got a code: %+v", m)
	}
}
