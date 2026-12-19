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
)

// TestAccountCodes walks the accounts.* and memory.* codes core sets: each is in en.json, and every one
// in it is used.
func TestAccountCodes(t *testing.T) {
	area := func(s string) bool {
		return strings.HasPrefix(s, "accounts.status.") || strings.HasPrefix(s, "accounts.detail.") || strings.HasPrefix(s, "memory.")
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
