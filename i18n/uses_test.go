package i18n_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/i18n"
)

// TestUses walks the module's Go code: every message id given to T, N or Text as a literal
// is in en.json, and every tui. and cli. id in it is a literal somewhere (the other areas
// have their own walkers: health, core).
func TestUses(t *testing.T) {
	used := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "dist" || (strings.HasPrefix(name, ".") && name != "..") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		check := func(lit *ast.BasicLit, always bool) {
			s, _ := strconv.Unquote(lit.Value)
			if i18n.Has(s) {
				used[s] = true
			} else if always {
				t.Errorf("%s: %s isn't in en.json", fset.Position(lit.Pos()), s)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && len(n.Args) > 0 {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "i18n" && (sel.Sel.Name == "T" || sel.Sel.Name == "N" || sel.Sel.Name == "Text") {
						if lit, ok := n.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							check(lit, true)
						}
					}
				}
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					check(n, false)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range i18n.IDs() {
		if frontendID(id) && !used[id] {
			t.Errorf("%s in en.json isn't used", id)
		}
	}
}

func frontendID(s string) bool {
	return strings.HasPrefix(s, "tui.") || strings.HasPrefix(s, "cli.")
}
