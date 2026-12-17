package forma_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

func TestErrorCodesListsEveryCode(t *testing.T) {
	t.Parallel()

	listed := forma.ErrorCodes()
	if declared := declaredCodes(t); !slices.Equal(declared, listed) {
		t.Errorf("ErrorCodes lists %v, errors.go declares %v", listed, declared)
	}

	kebab := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

	for index, code := range listed {
		if !kebab.MatchString(string(code)) || slices.Contains(listed[:index], code) {
			t.Errorf("error code %q is not unique kebab case", code)
		}
	}
}

func declaredCodes(t *testing.T) []forma.ErrorCode {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "errors.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	var codes []forma.ErrorCode

	for _, declaration := range file.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}

		for _, spec := range group.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}

			codes = append(codes, valueCodes(t, value)...)
		}
	}

	return codes
}

func valueCodes(t *testing.T, value *ast.ValueSpec) []forma.ErrorCode {
	t.Helper()

	codes := make([]forma.ErrorCode, 0, len(value.Values))

	for _, expression := range value.Values {
		literal, ok := expression.(*ast.BasicLit)
		if !ok {
			t.Fatalf("error code %v is not a string literal", expression)
		}

		code, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatal(err)
		}

		codes = append(codes, forma.ErrorCode(code))
	}

	return codes
}

func TestNestingTooDeep(t *testing.T) {
	t.Parallel()

	for name, current := range map[string]struct {
		source  string
		dialect *forma.Dialect
	}{
		"Astro markup in expressions": {strings.Repeat("{<a>", 2000), forma.Astro()},
		"Angular ICU messages":        {strings.Repeat("{a, select, b {", 2000), forma.Angular()},
	} {
		document := forma.Parse(current.source, current.dialect)
		checkDocument(t, document)

		if !slices.ContainsFunc(document.Errors, func(found forma.Error) bool {
			return found.Code == forma.ErrNestingTooDeep
		}) {
			t.Errorf("%s: 2000 levels report no %s", name, forma.ErrNestingTooDeep)
		}
	}
}
