package forma_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCoreNamesNoPreset(t *testing.T) {
	t.Parallel()

	presets := []string{
		"html.go", "vue.go", "astro.go", "svelte.go", "svelte_blocks.go", "angular.go",
		"angular_blocks.go",
	}
	files := parseSources(t)
	declared := map[string]string{}

	for _, name := range presets {
		file, ok := files[name]
		if !ok {
			t.Fatalf("preset file %s is missing", name)
		}

		for _, declaration := range file.Decls {
			for _, identifier := range declaredNames(declaration) {
				declared[identifier] = name
			}
		}
	}

	for name, file := range files {
		if slices.Contains(presets, name) {
			continue
		}

		ast.Inspect(file, func(node ast.Node) bool {
			if identifier, ok := node.(*ast.Ident); ok && declared[identifier.Name] != "" {
				t.Errorf("%s uses %s from %s", name, identifier.Name, declared[identifier.Name])
			}

			return true
		})
	}
}

func parseSources(t *testing.T) map[string]*ast.File {
	t.Helper()

	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]*ast.File{}

	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}

		files[path] = file
	}

	return files
}

func declaredNames(declaration ast.Decl) []string {
	switch current := declaration.(type) {
	case *ast.FuncDecl:
		if current.Recv != nil {
			return nil
		}

		return []string{current.Name.Name}
	case *ast.GenDecl:
		var names []string

		for _, spec := range current.Specs {
			switch spec := spec.(type) {
			case *ast.TypeSpec:
				names = append(names, spec.Name.Name)
			case *ast.ValueSpec:
				for _, name := range spec.Names {
					names = append(names, name.Name)
				}
			default:
			}
		}

		return names
	default:
		return nil
	}
}
