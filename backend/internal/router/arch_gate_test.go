package router_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"halo-canvas/internal/shared/opregistry"
)

func TestArchitectureBoundaries(t *testing.T) {
	internalRoot := filepath.Clean("..")
	fset := token.NewFileSet()

	err := filepath.WalkDir(internalRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, err := filepath.Rel(internalRoot, path)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)

		fileAST, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", slashRel, err)
		}

		// Gate 1: Bare `go ...` statements are forbidden inside module/ and router/ (must use shared/async.Go)
		if strings.HasPrefix(slashRel, "module/") || strings.HasPrefix(slashRel, "router/") {
			ast.Inspect(fileAST, func(n ast.Node) bool {
				if goStmt, ok := n.(*ast.GoStmt); ok {
					pos := fset.Position(goStmt.Pos())
					t.Errorf("arch gate violation at %s:%d: bare 'go' statement forbidden; use shared/async.Go", slashRel, pos.Line)
				}
				return true
			})
		}

		// Gate 2: GORM AutoMigrate is strictly forbidden across the entire codebase (use Goose SQL migrations)
		ast.Inspect(fileAST, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "AutoMigrate" {
				pos := fset.Position(sel.Pos())
				t.Errorf("arch gate violation at %s:%d: GORM AutoMigrate is strictly forbidden; use Goose migrations", slashRel, pos.Line)
			}
			return true
		})

		// Gate 3: float32 / float64 money or discount math is forbidden inside module/billing/
		if strings.HasPrefix(slashRel, "module/billing/") {
			ast.Inspect(fileAST, func(n ast.Node) bool {
				if ident, ok := n.(*ast.Ident); ok && (ident.Name == "float32" || ident.Name == "float64") {
					pos := fset.Position(ident.Pos())
					t.Errorf("arch gate violation at %s:%d: %s forbidden in module/billing; use shopspring/decimal", slashRel, pos.Line, ident.Name)
				}
				return true
			})
		}

		// Gate 4: Every Require("perm") in controller/ or router/ must be registered in opregistry.Default
		if strings.Contains(slashRel, "/controller/") || strings.HasPrefix(slashRel, "router/") {
			ast.Inspect(fileAST, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Require" {
					return true
				}
				for _, arg := range call.Args {
					lit, ok := arg.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					permCode, _ := strconv.Unquote(lit.Value)
					if !opregistry.Default.Exists(permCode) {
						t.Errorf("arch gate violation in %s: unregistered permission %q in Require()", slashRel, permCode)
					}
				}
				return true
			})
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
}
