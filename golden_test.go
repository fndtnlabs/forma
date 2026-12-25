package forma_test

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

const (
	inputSection        = "input"
	inputWithoutNewline = "input without newline"
)

var update = flag.Bool("update", false, "rewrite the goldens and divergences.txt from the output")

type golden struct {
	comment  string
	sections map[string]string
	order    []string
}

func readGolden(tb testing.TB, path string) *golden {
	tb.Helper()

	result := &golden{sections: map[string]string{}}
	current := ""
	lines := []string{}

	flush := func() {
		text := strings.Join(lines, "")
		if current == "" {
			result.comment = text
		} else {
			result.sections[current] = text
			result.order = append(result.order, current)
		}

		lines = nil
	}

	for line := range strings.Lines(readTestdata(tb, path)) {
		name, ok := sectionName(line)
		if !ok {
			lines = append(lines, line)

			continue
		}

		flush()

		current = name
	}

	flush()

	return result
}

func sectionName(line string) (string, bool) {
	trimmed := strings.TrimSuffix(line, "\n")
	if !strings.HasPrefix(trimmed, "-- ") || !strings.HasSuffix(trimmed, " --") ||
		len(trimmed) < len("-- x --") {
		return "", false
	}

	return strings.TrimSpace(trimmed[len("-- ") : len(trimmed)-len(" --")]), true
}

func (g *golden) format() string {
	var result strings.Builder

	result.WriteString(g.comment)

	for _, name := range g.order {
		fmt.Fprintf(&result, "-- %s --\n%s", name, g.sections[name])
	}

	return result.String()
}

func (g *golden) input(tb testing.TB) string {
	tb.Helper()

	if input, ok := g.sections[inputWithoutNewline]; ok {
		return strings.TrimSuffix(input, "\n")
	}

	input, ok := g.sections[inputSection]
	if !ok {
		tb.Fatalf("golden has no %q or %q section", inputSection, inputWithoutNewline)
	}

	return input
}

func (g *golden) set(name, text string) {
	if _, ok := g.sections[name]; !ok {
		g.order = append(g.order, name)
	}

	g.sections[name] = text
}

func goldenPaths(tb testing.TB) []string {
	tb.Helper()

	paths := testdataPaths(tb, "*/*.txtar")
	if len(paths) == 0 {
		tb.Fatal("no golden files in testdata")
	}

	return paths
}

func testdataPaths(tb testing.TB, pattern string) []string {
	tb.Helper()

	paths, err := fs.Glob(os.DirFS("testdata"), pattern)
	if err != nil {
		tb.Fatal(err)
	}

	return paths
}

func readTestdata(tb testing.TB, path string) string {
	tb.Helper()

	data, err := fs.ReadFile(os.DirFS("testdata"), path)
	if err != nil {
		tb.Fatal(err)
	}

	return string(data)
}

func writeTestdata(tb testing.TB, path, text string) {
	tb.Helper()

	root, err := os.OpenRoot("testdata")
	if err != nil {
		tb.Fatal(err)
	}

	err = root.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		tb.Fatal(err)
	}

	err = root.Close()
	if err != nil {
		tb.Fatal(err)
	}
}

func TestGoldens(t *testing.T) {
	t.Parallel()

	for _, path := range goldenPaths(t) {
		t.Run(strings.TrimSuffix(path, ".txtar"), func(t *testing.T) {
			t.Parallel()

			checkGolden(t, path)
		})
	}
}

func checkGolden(t *testing.T, path string) {
	t.Helper()

	preset, ok := dialects()[filepath.Base(filepath.Dir(path))]
	if !ok {
		t.Fatalf("%s is in no dialect directory", path)
	}

	file := readGolden(t, path)
	document := forma.Parse(file.input(t), preset())
	checkDocument(t, document)

	tree, errors := outline(document), errorList(document)

	if *update {
		file.set("tree", tree)
		file.set("errors", errors)

		writeTestdata(t, path, file.format())

		return
	}

	if tree != file.sections["tree"] {
		t.Errorf("tree differs\n--- want\n%s--- got\n%s", file.sections["tree"], tree)
	}

	if errors != file.sections["errors"] {
		t.Errorf("errors differ\n--- want\n%s--- got\n%s", file.sections["errors"], errors)
	}
}

func spanOf(span forma.Span) string {
	return fmt.Sprintf("%d..%d", span.Start, span.End)
}

func errorList(document *forma.Document) string {
	var result strings.Builder

	for _, found := range document.Errors {
		fmt.Fprintf(
			&result,
			"%s %s %q\n",
			spanOf(found.Span),
			found.Code,
			document.Source[found.Start:found.End],
		)
	}

	return result.String()
}
