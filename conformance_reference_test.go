package forma_test

import (
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

var reference = flag.String(
	"reference",
	"",
	"rewrite the must-report fixtures from this file of reference rows",
)

type referenceRow struct {
	Dialect  string             `json:"dialect"`
	Source   string             `json:"source"`
	Errors   [][2]int           `json:"errors"`
	Elements []referenceElement `json:"elements"`
	Texts    []referenceText    `json:"texts"`
}

type referenceElement struct {
	Name   string `json:"name"`
	Start  int    `json:"start"`
	Parent int    `json:"parent"`
}

type referenceText struct {
	Start  int `json:"start"`
	End    int `json:"end"`
	Parent int `json:"parent"`
}

type literalTree struct {
	elements map[int]*forma.Element
	texts    []*forma.Text
	parents  map[*forma.Text]*forma.Element
}

const (
	astroDialect   = "astro"
	svelteDialect  = "svelte"
	angularDialect = "angular"
)

func conformanceDialects() []string {
	return []string{"html", "vue", astroDialect, svelteDialect, angularDialect}
}

func TestConformanceReference(t *testing.T) {
	t.Parallel()

	if *reference != "" {
		writeReferenceFixtures(t, *reference)

		return
	}

	for _, dialect := range conformanceDialects() {
		preset := dialects()[dialect]

		for _, source := range referenceSources(t, dialect) {
			if len(forma.Parse(source, preset()).Errors) == 0 {
				t.Errorf("%s: no error where the reference rejects or restructures %q", dialect,
					source)
			}
		}
	}
}

func referenceSources(tb testing.TB, dialect string) []string {
	tb.Helper()

	var sources []string

	for line := range strings.Lines(readTestdata(tb, "conformance/reference/"+dialect+".jsonl")) {
		var source string

		err := json.Unmarshal([]byte(line), &source)
		if err != nil {
			tb.Fatal(err)
		}

		sources = append(sources, source)
	}

	return sources
}

func writeReferenceFixtures(t *testing.T, path string) {
	t.Helper()

	verdicts := mustReportSources(t, path)

	for _, dialect := range conformanceDialects() {
		if verdicts[dialect] == nil {
			continue
		}

		var lines strings.Builder

		for _, source := range verdicts[dialect] {
			encoded, err := json.Marshal(source)
			if err != nil {
				t.Fatal(err)
			}

			lines.Write(encoded)
			lines.WriteString("\n")
		}

		writeTestdata(t, "conformance/reference/"+dialect+".jsonl", lines.String())
	}
}

func mustReportSources(t *testing.T, path string) map[string][]string {
	t.Helper()

	rows, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}

	verdicts := map[string][]string{}

	for line := range strings.Lines(string(rows)) {
		var row referenceRow

		err = json.Unmarshal([]byte(line), &row)
		if err != nil {
			t.Fatal(err)
		}

		if mustReport(&row) && !slices.Contains(verdicts[row.Dialect], row.Source) {
			verdicts[row.Dialect] = append(verdicts[row.Dialect], row.Source)
		}
	}

	return verdicts
}

func mustReport(row *referenceRow) bool {
	preset := dialects()[row.Dialect]()

	switch {
	case row.Dialect == angularDialect:
		return len(row.Errors) > 0
	case row.Dialect == svelteDialect:
		return len(row.Errors) > 0 && !onlyInCode(forma.Parse(row.Source, preset), row.Errors)
	case len(row.Errors) > 0:
		return row.Dialect != astroDialect ||
			!onlyInScripts(forma.Parse(row.Source, preset), row.Errors)
	default:
	}

	preset.BrowserRepairs = false

	return restructures(row, literalTreeOf(forma.Parse(row.Source, preset)))
}

func onlyInScripts(document *forma.Document, errors [][2]int) bool {
	elements := slices.Collect(document.Elements())

	for _, found := range errors {
		if !slices.ContainsFunc(elements, func(element *forma.Element) bool {
			return element.Name == "script" && element.OpenEnd <= found[0] && found[0] < element.End
		}) {
			return false
		}
	}

	return true
}

func onlyInCode(document *forma.Document, errors [][2]int) bool {
	var code []forma.Span

	codeSpans(document.Roots, &code)

	for _, found := range errors {
		if !slices.ContainsFunc(code, func(span forma.Span) bool {
			return span.Start <= found[0] && found[0] <= span.End
		}) {
			return false
		}
	}

	return true
}

func codeSpans(nodes []forma.Node, code *[]forma.Span) {
	for _, node := range nodes {
		switch current := node.(type) {
		case *forma.Element:
			elementCodeSpans(current, code)
		case *forma.Block:
			for index := range current.Branches {
				branch := &current.Branches[index]
				*code = append(*code, forma.Span{Start: branch.NameSpan.End, End: branch.OpenEnd})
				codeSpans(branch.Children, code)
			}
		case *forma.Expression:
			*code = append(*code, current.Code)
			codeSpans(current.Children, code)
		default:
		}
	}
}

func elementCodeSpans(element *forma.Element, code *[]forma.Span) {
	for _, attribute := range element.Attributes {
		if attribute.Expression != nil {
			*code = append(*code, attribute.Expression.Code)
		}

		codeSpans(attribute.Parts, code)
	}

	if element.Content == forma.RawText {
		*code = append(*code, forma.Span{Start: element.OpenEnd, End: element.End})
	}

	codeSpans(element.Children, code)
}

func literalTreeOf(document *forma.Document) *literalTree {
	tree := &literalTree{
		elements: map[int]*forma.Element{},
		parents:  map[*forma.Text]*forma.Element{},
	}

	for element := range document.Elements() {
		tree.elements[element.Start] = element
		tree.addTexts(element.Children, element)
	}

	tree.addTexts(document.Roots, nil)

	return tree
}

func (l *literalTree) addTexts(nodes []forma.Node, parent *forma.Element) {
	for _, node := range nodes {
		switch current := node.(type) {
		case *forma.Text:
			l.texts = append(l.texts, current)
			l.parents[current] = parent
		case *forma.Expression:
			l.addTexts(current.Children, parent)
		default:
		}
	}
}

func restructures(row *referenceRow, tree *literalTree) bool {
	return !slices.Contains(referenceArtifacts(), row.Source) &&
		(movesElements(row, tree) || movesText(row, tree))
}

func movesElements(row *referenceRow, tree *literalTree) bool {
	written := map[int]bool{}

	for _, element := range row.Elements {
		written[element.Start] = true

		literal, ok := tree.elements[element.Start]
		if !ok || literal.Name != element.Name || startOf(literal.Parent) != element.Parent {
			return true
		}
	}

	for start := range tree.elements {
		if !written[start] {
			return true
		}
	}

	return false
}

func movesText(row *referenceRow, tree *literalTree) bool {
	for _, text := range row.Texts {
		index := slices.IndexFunc(tree.texts, func(literal *forma.Text) bool {
			return literal.Start < text.End && text.Start < literal.End
		})
		if index < 0 || startOf(tree.parents[tree.texts[index]]) != text.Parent {
			return true
		}
	}

	return false
}

func referenceArtifacts() []string {
	return []string{
		"<select><div>div 1</div><button>button</button><div>div 2</div><datalist><option>" +
			"option</option></datalist><div>div 3</div></select>",
		"<select><div><option><img>option</option></div></select>",
		"<frameset><frame><frameset><frame></frameset><noframes></noframes></frameset>",
	}
}

func startOf(element *forma.Element) int {
	if element == nil {
		return -1
	}

	return element.Start
}
