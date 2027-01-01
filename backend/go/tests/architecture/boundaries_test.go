package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const root = "github.com/AnilKumarSingh9856/healthos/backend/go/internal/"

func within(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func allowed(source, dependency string) bool {
	if source == "modules/identity/internal/domain/profile.go" &&
		dependency == "golang.org/x/text/unicode/norm" {
		return true
	}
	dep := strings.TrimPrefix(dependency, root)
	if strings.HasPrefix(source, "platform/") || strings.HasPrefix(source, "shared/") {
		return !strings.HasPrefix(dep, "modules/") && !within(dep, "app")
	}
	module, layer, ok := strings.Cut(strings.TrimPrefix(source, "modules/"), "/internal/")
	if !ok {
		return true
	}
	if within(dep, "app") {
		return false
	}
	own := "modules/" + module + "/internal/"
	if strings.HasPrefix(dep, "modules/") && !strings.HasPrefix(dep, own) && strings.Count(dep, "/") > 1 {
		return false
	}
	domain := strings.HasPrefix(layer, "domain/")
	if !domain && !strings.HasPrefix(layer, "application/") {
		return true
	}
	if strings.HasPrefix(dep, "modules/") {
		return within(dep, own+"domain") || (!domain && (within(dep, own+"application") || strings.Count(dep, "/") == 1))
	}
	if strings.HasPrefix(dep, "shared/") || dep == "github.com/google/uuid" {
		return true
	}
	first, _, _ := strings.Cut(dep, "/")
	return !strings.Contains(first, ".") && !strings.HasPrefix(dependency, root) && !within(dep, "net/http") && !within(dep, "database") && !within(dep, "log")
}

func TestBoundaries(t *testing.T) {
	base := filepath.Join("..", "..", "internal")
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			dep, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if !allowed(filepath.ToSlash(source), dep) {
				t.Errorf("%s must not import %s", source, dep)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestForbiddenImports(t *testing.T) {
	for _, pair := range [][2]string{
		{"platform/config/config.go", root + "modules/identity"},
		{"modules/identity/internal/domain/user.go", "net/http"},
		{"modules/identity/internal/domain/user.go", root + "platform/config"},
		{"modules/identity/internal/domain/user.go", "github.com/jackc/pgx/v5"},
		{"modules/identity/internal/application/create.go", root + "modules/identity/internal/adapters/outbound/postgres"},
		{"modules/identity/internal/application/create.go", root + "modules/auth/internal/domain"},
		{"modules/auth/internal/domain/credentials.go", "golang.org/x/text/unicode/norm"},
	} {
		if allowed(pair[0], pair[1]) {
			t.Errorf("permitted %s -> %s", pair[0], pair[1])
		}
	}
}

func TestAuthenticatedActorIsCreatedOnlyByAuthTransport(t *testing.T) {
	base := filepath.Join("..", "..", "internal")
	var writers []string
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if ok && selector.Sel.Name == "WithAuthenticated" {
				source, _ := filepath.Rel(base, path)
				writers = append(writers, filepath.ToSlash(source))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(writers) != 1 || writers[0] != "modules/auth/internal/adapters/http/routes.go" {
		t.Fatalf("authenticated actor construction must remain in Auth transport, found %v", writers)
	}
}
