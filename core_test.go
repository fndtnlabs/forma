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
	declared := presetDeclarations(t, files, presets)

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

func presetDeclarations(
	t *testing.T,
	files map[string]*ast.File,
	presets []string,
) map[string]string {
	t.Helper()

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

	return declared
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
			names = append(names, specNames(spec)...)
		}

		return names
	default:
		return nil
	}
}

func specNames(spec ast.Spec) []string {
	switch current := spec.(type) {
	case *ast.TypeSpec:
		return []string{current.Name.Name}
	case *ast.ValueSpec:
		names := make([]string, 0, len(current.Names))
		for _, name := range current.Names {
			names = append(names, name.Name)
		}

		return names
	default:
		return nil
	}
}
