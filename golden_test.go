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

var update = flag.Bool("update", false, "rewrite the golden files and divergences.txt")

func dialects() map[string]func() *forma.Dialect {
	return map[string]func() *forma.Dialect{
		"html":    forma.HTML,
		"vue":     forma.Vue,
		"astro":   forma.Astro,
		"svelte":  forma.Svelte,
		"angular": forma.Angular,
		"zero": func() *forma.Dialect {
			return &forma.Dialect{}
		},
	}
}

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

func (file *golden) format() string {
	var result strings.Builder

	result.WriteString(file.comment)

	for _, name := range file.order {
		fmt.Fprintf(&result, "-- %s --\n%s", name, file.sections[name])
	}

	return result.String()
}

func (file *golden) input() string {
	if input, ok := file.sections[inputWithoutNewline]; ok {
		return strings.TrimSuffix(input, "\n")
	}

	return file.sections[inputSection]
}

func (file *golden) set(name, text string) {
	if _, ok := file.sections[name]; !ok {
		file.order = append(file.order, name)
	}

	file.sections[name] = text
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
	document := forma.Parse(file.input(), preset())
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

func outline(document *forma.Document) string {
	var result strings.Builder

	writeNodes(&result, document.Source, document.Roots, 0)

	return result.String()
}

func writeNodes(result *strings.Builder, source string, nodes []forma.Node, depth int) {
	for _, node := range nodes {
		writeNode(result, source, node, depth)
	}
}

func writeNode(result *strings.Builder, source string, node forma.Node, depth int) {
	indent := strings.Repeat("  ", depth)

	switch current := node.(type) {
	case *forma.Element:
		writeElement(result, source, current, depth)
	case *forma.Block:
		writeBlock(result, source, current, depth)
	case *forma.Text:
		fmt.Fprintf(result, "%s%q %s\n", indent, current.Text, spanOf(current.Span))
	case *forma.Expression:
		writeExpression(result, source, current, depth)
	case *forma.Comment:
		fmt.Fprintf(result, "%s<!--> %s\n", indent, spanOf(current.Span))
	case *forma.Doctype:
		fmt.Fprintf(result, "%s<!doctype> %s\n", indent, spanOf(current.Span))
	case *forma.Frontmatter:
		fmt.Fprintf(
			result,
			"%s--- %s code %s\n",
			indent,
			spanOf(current.Span),
			spanOf(current.Code),
		)
	default:
		fmt.Fprintf(result, "%s? %T\n", indent, node)
	}
}

func writeElement(result *strings.Builder, source string, element *forma.Element, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s<%s> %s open-end %d", indent, element.Name, spanOf(element.Span),
		element.OpenEnd)

	if element.SelfClosing {
		result.WriteString(" self-closing")
	}

	if element.EndTag != nil {
		fmt.Fprintf(result, " end-tag %s", spanOf(*element.EndTag))
	}

	if element.Content != forma.Normal {
		fmt.Fprintf(result, " %s", contentNames()[element.Content])
	}

	result.WriteString("\n")

	for _, attribute := range element.Attributes {
		writeAttribute(result, source, &attribute, depth+1)
	}

	for _, comment := range element.Comments {
		fmt.Fprintf(result, "%s  // %s\n", indent, spanOf(comment.Span))
	}

	writeNodes(result, source, element.Children, depth+1)
}

func writeBlock(result *strings.Builder, source string, block *forma.Block, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s#%s %s", indent, block.Name, spanOf(block.Span))

	if block.Void {
		result.WriteString(" void")
	}

	result.WriteString("\n")

	for index := range block.Branches {
		branch := &block.Branches[index]
		writeNodes(result, source, branch.Leading, depth+1)
		fmt.Fprintf(result, "%s  :%s %s name %s header %s %q open-end %d", indent, branch.Name,
			spanOf(branch.Span), spanOf(branch.NameSpan), spanOf(branch.Header),
			source[branch.Header.Start:branch.Header.End], branch.OpenEnd)

		if branch.EndTag != nil {
			fmt.Fprintf(result, " end-tag %s", spanOf(*branch.EndTag))
		}

		result.WriteString("\n")
		writeNodes(result, source, branch.Children, depth+2)
	}
}

func writeAttribute(
	result *strings.Builder,
	source string,
	attribute *forma.Attribute,
	depth int,
) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s@%s %s", indent, attribute.Name, spanOf(attribute.Span))

	switch {
	case attribute.Parts != nil:
		fmt.Fprintf(result, " parts %s", spanOf(attribute.ValueSpan))
	case attribute.HasValue && attribute.Expression == nil:
		fmt.Fprintf(result, " value %s %q", spanOf(attribute.ValueSpan), attribute.Value)
	default:
	}

	result.WriteString("\n")

	if attribute.Expression != nil {
		writeExpression(result, source, attribute.Expression, depth+1)
	}

	writeNodes(result, source, attribute.Parts, depth+1)
}

func writeExpression(
	result *strings.Builder,
	source string,
	expression *forma.Expression,
	depth int,
) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s{} %s code %s", indent, spanOf(expression.Span), spanOf(expression.Code))

	for _, marker := range []struct {
		name string
		set  bool
	}{
		{"empty", expression.Empty},
		{"spread", expression.Spread},
		{"sole", expression.SoleElement},
	} {
		if marker.set {
			fmt.Fprintf(result, " %s", marker.name)
		}
	}

	for _, run := range expression.Markup {
		fmt.Fprintf(result, " markup %s", spanOf(run))
	}

	result.WriteString("\n")
	writeNodes(result, source, expression.Children, depth+1)
}

func contentNames() map[forma.Content]string {
	return map[forma.Content]string{
		forma.Normal:           "normal",
		forma.Void:             "void",
		forma.RawText:          "raw-text",
		forma.EscapableRawText: "escapable-raw-text",
		forma.PlainText:        "plain-text",
		forma.Opaque:           "opaque",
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
