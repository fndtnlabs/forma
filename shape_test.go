package forma_test

import (
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

type shape struct {
	files    *token.FileSet
	scope    *types.Scope
	uses     map[*ast.Ident]types.Object
	name     string
	dialects map[string]types.Object
}

func readShape(t *testing.T) *shape {
	t.Helper()

	read := &shape{
		files:    token.NewFileSet(),
		uses:     map[*ast.Ident]types.Object{},
		dialects: map[string]types.Object{},
	}
	sources := read.parse(t)
	read.name = sources[0].Name.Name
	config := types.Config{Importer: importer.ForCompiler(read.files, "gc", exportData(t))}

	checked, err := config.Check(read.name, read.files, sources, &types.Info{Uses: read.uses})
	if err != nil {
		t.Fatal(err)
	}

	read.scope = checked.Scope()

	for _, name := range read.scope.Names() {
		if object := read.scope.Lookup(name); object.Exported() &&
			strings.HasSuffix(typeText(object), ") *Dialect") {
			read.dialects[strings.ToLower(name)] = object
		}
	}

	return read
}

func exportData(t *testing.T) importer.Lookup {
	t.Helper()

	listed, err := exec.CommandContext(
		t.Context(), "go", "list", "-export", "-deps", "-f", "{{.ImportPath}} {{.Export}}", ".",
	).Output()
	if err != nil {
		t.Fatal(err)
	}

	paths := map[string]string{}

	for line := range strings.Lines(string(listed)) {
		name, path, _ := strings.Cut(strings.TrimSpace(line), " ")
		paths[name] = path
	}

	return func(name string) (io.ReadCloser, error) {
		return os.DirFS(filepath.Dir(paths[name])).Open(filepath.Base(paths[name]))
	}
}

func (s *shape) parse(t *testing.T) []*ast.File {
	t.Helper()

	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	var sources []*ast.File

	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}

		source, err := parser.ParseFile(s.files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}

		sources = append(sources, source)
	}

	return sources
}

func (s *shape) fileAt(position token.Pos) string {
	return s.files.Position(position).Filename
}

func (s *shape) dialectAt(position token.Pos) string {
	name, _, _ := strings.Cut(strings.TrimSuffix(s.fileAt(position), ".go"), "_")
	if s.dialects[name] == nil {
		return ""
	}

	return name
}

func typeText(object types.Object) string {
	described := object.Type()
	if _, ok := object.(*types.TypeName); ok {
		described = described.Underlying()
	}

	return types.TypeString(described, unqualified)
}

func unqualified(*types.Package) string {
	return ""
}

func TestDialectsStayApart(t *testing.T) {
	t.Parallel()

	read := readShape(t)

	for identifier, used := range read.uses {
		owner := read.dialectAt(used.Pos())
		user := read.dialectAt(identifier.Pos())

		if owner == "" || owner == user || user != "" && used == read.dialects[owner] {
			continue
		}

		t.Errorf("%s uses %s of %s; only %s_*.go and another dialect through %s() may",
			read.files.Position(identifier.Pos()), used.Name(), read.fileAt(used.Pos()), owner,
			read.dialects[owner].Name())
	}
}

func TestSharedNamesHaveOneShapeAndOnePlace(t *testing.T) {
	t.Parallel()

	read := readShape(t)

	for name, want := range map[string]string{
		"Parse":      read.name + ".go func(source string, dialect *Dialect) *Document",
		"Span":       "tree.go struct{Start int; End int}",
		"Error":      "errors.go struct{Span; Code ErrorCode}",
		"ErrorCode":  "errors.go string",
		"ErrorCodes": "errors.go func() []ErrorCode",
	} {
		if object := read.scope.Lookup(name); object == nil {
			t.Errorf("%s is missing", name)
		} else if got := read.fileAt(object.Pos()) + " " + typeText(object); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}

	read.requireFields(t, "Document", "tree.go", "Source string", "Roots []Node", "Errors []Error")
	read.requireFields(t, "Dialect", "dialect.go", "rules presetRules")

	for name, constructor := range read.dialects {
		want := name + ".go func() *Dialect"
		if got := read.fileAt(constructor.Pos()) + " " + typeText(constructor); got != want {
			t.Errorf("%s is %q, want %q", constructor.Name(), got, want)
		}

		if dialects()[name] == nil {
			t.Errorf("dialects() lacks %s, so no golden, invariant or fuzz test reads it", name)
		}
	}
}

func (s *shape) requireFields(t *testing.T, name, file string, fields ...string) {
	t.Helper()

	object := s.scope.Lookup(name)
	if object == nil || s.fileAt(object.Pos()) != file {
		t.Errorf("%s declares no %s", file, name)

		return
	}

	declared, ok := object.Type().Underlying().(*types.Struct)
	if !ok {
		t.Errorf("%s is not a struct", name)

		return
	}

	var written []string

	for field := range declared.Fields() {
		written = append(written, field.Name()+" "+typeText(field))
	}

	for _, field := range fields {
		if !slices.Contains(written, field) {
			t.Errorf("%s has no field %s", name, field)
		}
	}
}

func TestErrorCodesListsEveryCode(t *testing.T) {
	t.Parallel()

	read := readShape(t)

	var declared []*types.Const

	for _, name := range read.scope.Names() {
		if code, ok := read.scope.Lookup(name).(*types.Const); ok &&
			types.TypeString(code.Type(), unqualified) == "ErrorCode" {
			declared = append(declared, code)
		}
	}

	slices.SortFunc(declared, func(left, right *types.Const) int {
		return int(left.Pos() - right.Pos())
	})

	codes := make([]forma.ErrorCode, 0, len(declared))

	for _, declaration := range declared {
		code := constant.StringVal(declaration.Val())
		codes = append(codes, forma.ErrorCode(code))

		if name := "Err" + strings.ReplaceAll(code, "-", ""); code != strings.ToLower(code) ||
			!strings.EqualFold(name, declaration.Name()) {
			t.Errorf("%s has the code %q", declaration.Name(), code)
		}
	}

	if listed := forma.ErrorCodes(); !slices.Equal(codes, listed) {
		t.Errorf("ErrorCodes lists %v, errors.go declares %v", listed, codes)
	}
}
