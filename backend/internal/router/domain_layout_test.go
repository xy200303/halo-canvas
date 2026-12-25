package router_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func domainLayer(relSlash string) (domain, layer string) {
	if !strings.HasPrefix(relSlash, "module/") {
		return "", ""
	}
	parts := strings.Split(strings.TrimPrefix(relSlash, "module/"), "/")
	if len(parts) < 2 {
		return parts[0], ""
	}
	// Example: module/iam/service/login.go -> domain="iam", layer="service"
	// If file is directly in module/iam/foo.go -> len(parts)==2, parts[1] has ".go"
	if strings.HasSuffix(parts[1], ".go") {
		return parts[0], parts[1]
	}
	return parts[0], parts[1]
}

var sqlStatement = regexp.MustCompile(`(?i)^\s*(select\s+.+\s+from\s+|update\s+\S+\s+set\s+|delete\s+from\s+|insert\s+into\s+|with\s+\w+\s+as\s*\()`)

func forbiddenDependency(domain, layer, target string, sameDomain bool, dep string) bool {
	if target == "database/sql" ||
		strings.HasPrefix(target, "gorm.io/") ||
		strings.HasPrefix(target, "github.com/jackc/pgx") ||
		strings.HasPrefix(target, "github.com/casbin/gorm-adapter") ||
		target == "halo-canvas/internal/infrastructure/database" {
		return layer != "model"
	}
	if target == "github.com/gin-gonic/gin" || target == "halo-canvas/internal/middleware" {
		return layer != "controller"
	}
	if !sameDomain || layer == dep || dep == "" {
		return false
	}
	switch layer {
	case "controller":
		return dep != "service" && dep != "dto" && dep != "contract"
	case "service":
		if domain == "gateway" && dep == "provider" {
			return false
		}
		return dep != "contract"
	case "model", "client", "worker":
		return dep != "service" && dep != "contract"
	case "provider":
		return dep != "contract"
	case "contract", "dto":
		return true
	}
	return false
}

func TestDomainMVCLayoutAndDependencies(t *testing.T) {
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
		domain, layer := domainLayer(slashRel)
		if domain == "" {
			return nil
		}

		switch layer {
		case "contract", "controller", "dto", "model", "service", "client", "worker", "provider":
		default:
			t.Errorf("domain layout violation: %s must reside in an MVC layer directory (contract/controller/dto/model/service/client/worker/provider), got %q", slashRel, layer)
		}

		fileAST, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", slashRel, err)
		}

		for _, imp := range fileAST.Imports {
			target, _ := strconv.Unquote(imp.Path.Value)
			other, dep := domainLayer(strings.TrimPrefix(target, "halo-canvas/internal/"))
			if other != "" && domain != other && dep != "contract" {
				t.Errorf("cross-domain violation: %s can only import %s/contract, actual import: %s", slashRel, other, target)
			}
			if forbiddenDependency(domain, layer, target, domain == other, dep) {
				t.Errorf("layer dependency violation: %s (layer=%s) is forbidden from importing %s", slashRel, layer, target)
			}
		}

		if layer == "model" {
			return nil
		}

		ast.Inspect(fileAST, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, _ := strconv.Unquote(lit.Value)
			if sqlStatement.MatchString(strings.Join(strings.Fields(val), " ")) {
				t.Errorf("SQL isolation violation: business SQL in %s must move into %s/model", slashRel, domain)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
}
