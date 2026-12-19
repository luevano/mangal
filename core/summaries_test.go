package core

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

// TestSummaryCodes walks every plan summary, line, warning and blocked code core and
// library set: each has its wording in i18n/en.json, and every one in it is used.
func TestSummaryCodes(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	lib, _ := filepath.Glob("../library/*.go")
	files = append(files, lib...)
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
				if s, _ := strconv.Unquote(lit.Value); planCode(s) {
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
		t.Fatal("no summary codes found")
	}
	for _, id := range i18n.IDs() {
		if planCode(id) && !used[id] {
			t.Errorf("%s in en.json isn't used", id)
		}
	}
}

func planCode(s string) bool {
	return strings.HasPrefix(s, "plan.summary.") || strings.HasPrefix(s, "plan.line.") || strings.HasPrefix(s, "health.nothing.") || strings.HasPrefix(s, "health.watch_fix.") || strings.HasPrefix(s, "health.done.") || strings.HasPrefix(s, "journal.summary.") || strings.HasPrefix(s, "jobs.summary.") || strings.HasPrefix(s, "plan.warning.") || strings.HasPrefix(s, "plan.blocked.")
}

func TestSummaryText(t *testing.T) {
	if got := renameSummary(1, 1).String(); got != "rename 1 folders, 1 chapter files" {
		t.Errorf("got %q", got)
	}
	if got := forgetSummary(make([]storage.Manga, 2)).String(); got != "forget 2 mangas" {
		t.Errorf("got %q", got)
	}
}
