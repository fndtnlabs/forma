package forma_test

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/fndtnlabs/forma"
)

func dialects() map[string]func() *forma.Dialect {
	return map[string]func() *forma.Dialect{
		"html":   forma.HTML,
		"vue":    forma.Vue,
		"astro":  forma.Astro,
		"svelte": forma.Svelte,
		"zero": func() *forma.Dialect {
			return &forma.Dialect{}
		},
	}
}

func TestDialectFunctionsSeeEachTag(t *testing.T) {
	t.Parallel()

	startTags := map[string]bool{}

	dialect := &forma.Dialect{
		Fragments: true,
		Content: func(tag forma.Tag) forma.Content {
			if len(tag.Attributes) == 0 {
				return forma.Normal
			}

			startTags[fmt.Sprintf("%s root=%v verbatim=%v foreign=%v attributes=%d",
				tag.Name, tag.Root, tag.Verbatim, tag.Foreign, len(tag.Attributes))] = true

			return forma.Normal
		},
		Verbatim: verbatimPre,
	}

	forma.Parse(`<pre a b><i c></i></pre><svg d><g e/></svg><><p f></p></>`, dialect)

	want := map[string]bool{
		"pre root=true verbatim=false foreign=false attributes=2": true,
		"i root=false verbatim=true foreign=false attributes=1":   true,
		"svg root=true verbatim=false foreign=true attributes=1":  true,
		"g root=false verbatim=false foreign=true attributes=1":   true,
		"p root=false verbatim=false foreign=false attributes=1":  true,
	}
	if !maps.Equal(startTags, want) {
		t.Errorf("Content saw start tags\n%q\nwant\n%q", slices.Sorted(maps.Keys(startTags)),
			slices.Sorted(maps.Keys(want)))
	}
}

func verbatimPre(tag forma.Tag) bool {
	return tag.Name == "pre"
}

func TestExpressionSyntaxes(t *testing.T) {
	t.Parallel()

	source := "<p>{a}} {{ b }}</p>"

	for name, current := range map[string]struct {
		expressions forma.Expressions
		want        int
	}{
		"none":                      {nil, 0},
		"JavaScript value":          {forma.JavaScript{}, 2},
		"JavaScript pointer":        {&forma.JavaScript{}, 2},
		"interpolation value":       {forma.Interpolation{Open: "{{", Close: "}}"}, 1},
		"interpolation pointer":     {&forma.Interpolation{Open: "{{", Close: "}}"}, 1},
		"interpolation without end": {forma.Interpolation{Open: "{{"}, 0},
		"Svelte":                    {forma.Svelte().Expressions, 2},
	} {
		document := forma.Parse(source, &forma.Dialect{Expressions: current.expressions})

		if got := childExpressions(document); got != current.want {
			t.Errorf("%s: %d expressions, want %d", name, got, current.want)
		}
	}
}

func childExpressions(document *forma.Document) int {
	count := 0

	for element := range document.Elements() {
		for _, child := range element.Children {
			if _, ok := child.(*forma.Expression); ok {
				count++
			}
		}
	}

	return count
}

func TestADialectCopyKeepsItsBlocks(t *testing.T) {
	t.Parallel()

	const source = "{#if a}b{/if}"

	dialect := *forma.Svelte()

	document := forma.Parse(source, &dialect)
	if _, ok := document.Roots[0].(*forma.Block); !ok || len(document.Errors) > 0 {
		t.Errorf("a copy of Svelte reads %q without its block: %v", source, document.Errors)
	}
}

func TestParseWithoutDialect(t *testing.T) {
	t.Parallel()

	document := forma.Parse("<A></a>", nil)
	if document.Dialect == nil || len(document.Errors) != 2 {
		t.Errorf("a nil dialect is not the zero Dialect: %v", document.Errors)
	}
}

func TestBrowserRepairsIgnoreNameCase(t *testing.T) {
	t.Parallel()

	for _, names := range []forma.Names{forma.Exact, forma.Preserve} {
		dialect := forma.HTML()
		dialect.Names = names

		for source, want := range map[string]forma.ErrorCode{
			"<P><DIV></DIV></P>": forma.ErrImpliedParagraphEnd,
			"<TABLE>x</TABLE>":   forma.ErrFosterParentedContent,
		} {
			document := forma.Parse(source, dialect)
			if len(document.Errors) != 1 || document.Errors[0].Code != want {
				t.Errorf("names %d: %q reports %v, want %s", names, source, document.Errors, want)
			}
		}
	}

	if content := forma.HTML().Content(forma.Tag{Name: "SCRIPT"}); content != forma.RawText {
		t.Errorf("HTML content gives SCRIPT %d, want RawText", content)
	}
}

func TestSvelteDirectiveValuesNeedSvelteExpressions(t *testing.T) {
	t.Parallel()

	const source = `<div on:click="go" a=b{c}></div>`

	withoutExpressions := forma.Svelte()
	withoutExpressions.Expressions = nil

	for name, current := range map[string]struct {
		dialect *forma.Dialect
		errors  bool
	}{
		"Svelte":                     {forma.Svelte(), true},
		"Svelte without expressions": {withoutExpressions, false},
	} {
		document := forma.Parse(source, current.dialect)
		if (len(document.Errors) > 0) != current.errors {
			t.Errorf("%s: errors %v; want errors %v", name, document.Errors, current.errors)
		}
	}
}

func TestTagNameStarts(t *testing.T) {
	t.Parallel()

	invalidStart := forma.ErrInvalidFirstCharacterOfTagName
	unclosed := []forma.ErrorCode{
		forma.ErrEOFInExpression, invalidStart, forma.ErrUnexpectedCloseBrace,
	}

	for _, current := range []struct {
		name    string
		source  string
		dialect *forma.Dialect
		want    parsed
	}{
		{
			"HTML private name", "<p><#A/></p>", forma.HTML(),
			parsed{`<p>"<#A/>"</>`, []forma.ErrorCode{invalidStart}},
		},
		{
			"HTML underscore", "<p><_A/></p>", forma.HTML(),
			parsed{`<p>"<_A/>"</>`, []forma.ErrorCode{invalidStart}},
		},
		{
			"Vue private name", "<template><#A/></template>", forma.Vue(),
			parsed{`<template>"<#A/>"</>`, []forma.ErrorCode{invalidStart}},
		},
		{
			"Vue underscore", "<template><_A/></template>", forma.Vue(),
			parsed{`<template>"<_A/>"</>`, []forma.ErrorCode{invalidStart}},
		},
		{
			"Astro content", "<p><_A/></p>", forma.Astro(),
			parsed{`<p>"<_A/>"</>`, []forma.ErrorCode{invalidStart}},
		},
		{
			"Astro fragment in code", "{<><_A/></>}", forma.Astro(),
			parsed{"{<><_A/></>}", []forma.ErrorCode{invalidStart}},
		},
		{
			"component in code", "{<_A.b/>}", forma.Astro(),
			parsed{"{<_A.b/>}", nil},
		},
		{
			"component closed in code", "{<$a.b></ $a.b>}", forma.Astro(),
			parsed{"{<$a.b></ $a.b>}", nil},
		},
		{
			"component with type arguments in code", "{<é.b<T>/>}", forma.Astro(),
			parsed{"{<é.b<T>/>}", nil},
		},
		{
			"component after space in code", "{<\v_A.b></\ufeff_A.b>}{<_A.b/\v>}", forma.Astro(),
			parsed{"{<\v_A.b></\ufeff_A.b>}{<_A.b/\v>}", nil},
		},
		{
			"private name in code", "{<#A/>}", forma.Astro(),
			parsed{"{<#A/>}}", unclosed},
		},
		{
			"private name with a member in code", "{<#A.b/>}", forma.Astro(),
			parsed{"{<#A.b/>}}", unclosed},
		},
		{
			"digit in code", "{<1/>}", forma.Astro(),
			parsed{"{<1/>}}", unclosed},
		},
		{
			"name that ends in a dot in code", "{<_./>}", forma.Astro(),
			parsed{"{<_./>}", []forma.ErrorCode{forma.ErrInvalidTagName}},
		},
		{
			"namespace before a dot", "<A:./>", forma.Astro(),
			parsed{"<A:.></>", nil},
		},
		{
			"comment after an end tag solidus", "<p><//**/p></p>", forma.Astro(),
			parsed{"<p>?</>", []forma.ErrorCode{invalidStart}},
		},
		{
			"type parameters at the start of content", "{<a,>() => b</a>}", forma.Astro(),
			parsed{"{<a,>() => b</a>}", nil},
		},
		{
			"private name in an end tag", "<p></#A></p>", forma.Astro(),
			parsed{"<p>?</>", []forma.ErrorCode{invalidStart}},
		},
	} {
		t.Run(current.name, func(t *testing.T) {
			t.Parallel()

			got := parseOutline(current.source, current.dialect)
			if got.tree != current.want.tree || !slices.Equal(got.errors, current.want.errors) {
				t.Errorf("%q reads %s %v, want %s %v", current.source, got.tree, got.errors,
					current.want.tree, current.want.errors)
			}
		})
	}
}

func sketch(source string, nodes []forma.Node) string {
	var result strings.Builder

	for _, node := range nodes {
		switch current := node.(type) {
		case *forma.Element:
			result.WriteString(sketchElement(source, current))
		case *forma.Expression:
			result.WriteString("{" + source[current.Code.Start:current.Code.End] + "}")
		case *forma.Text:
			result.WriteString(strconv.Quote(current.Text))
		default:
			result.WriteString("?")
		}
	}

	return result.String()
}

func sketchElement(source string, element *forma.Element) string {
	var result strings.Builder

	result.WriteString("<" + element.Name)

	for _, attribute := range element.Attributes {
		result.WriteString(" " + attribute.Name)

		if attribute.Parts != nil {
			result.WriteString("=" + sketch(source, attribute.Parts))
		}
	}

	result.WriteString(">" + sketch(source, element.Children) + "</>")

	return result.String()
}

func errorCodes(document *forma.Document) []forma.ErrorCode {
	codes := make([]forma.ErrorCode, 0, len(document.Errors))
	for _, found := range document.Errors {
		codes = append(codes, found.Code)
	}

	return codes
}

type parsed struct {
	tree   string
	errors []forma.ErrorCode
}

func parseOutline(source string, dialect *forma.Dialect) parsed {
	document := forma.Parse(source, dialect)

	return parsed{sketch(source, document.Roots), errorCodes(document)}
}

type customCase struct {
	source  string
	dialect *forma.Dialect
	without *forma.Dialect
	want    parsed
}

func checkCustomDialects(t *testing.T, cases map[string]customCase) {
	t.Helper()

	for name, current := range cases {
		got := parseOutline(current.source, current.dialect)
		if got.tree != current.want.tree || !slices.Equal(got.errors, current.want.errors) {
			t.Errorf("%s: %q reads %s %v, want %s %v", name, current.source, got.tree, got.errors,
				current.want.tree, current.want.errors)
		}

		without := parseOutline(current.source, current.without)
		if without.tree == got.tree && slices.Equal(without.errors, got.errors) {
			t.Errorf("%s: %q reads the same without the option", name, current.source)
		}
	}
}

func TestCustomDialectOptions(t *testing.T) {
	t.Parallel()

	repairedLists := forma.HTML()
	repairedLists.ImpliedEnds = map[string][]string{"li": {"li"}}
	components := &forma.Dialect{
		SelfClosing: func(tag forma.Tag) bool {
			return strings.HasPrefix(tag.Name, "x-")
		},
		Rendering: func(tag forma.Tag) forma.Rendering {
			if tag.Name == "Card" {
				return forma.RenderedUnknown
			}

			return forma.RenderedAsWritten
		},
	}
	directives := &forma.Dialect{
		Expressions: forma.Svelte().Expressions,
		Directives: []forma.Directive{
			{Prefix: "x-", Named: true, NameEnd: ":", DynamicArgument: true},
			{Prefix: "on:", Named: true, ExpressionValue: true},
		},
		Verbatim: verbatimPre,
	}

	checkCustomDialects(t, map[string]customCase{
		"implied ends": {
			"<list><item>a<item>b</item></list>",
			&forma.Dialect{ImpliedEnds: map[string][]string{"item": {"item"}}}, &forma.Dialect{},
			parsed{`<list><item>"a"</><item>"b"</></>`, []forma.ErrorCode{forma.ErrImpliedEnd}},
		},
		"implied ends with browser repairs": {
			"<ul><li>a<li>b</li></ul>", repairedLists, forma.HTML(),
			parsed{`<ul><li>"a"</><li>"b"</></>`, []forma.ErrorCode{forma.ErrImpliedEnd}},
		},
		"self-closing": {
			"<x-icon/><Card/><div/>", components, &forma.Dialect{},
			parsed{
				"<x-icon></><Card></><div></>",
				[]forma.ErrorCode{
					forma.ErrNonVoidHTMLElementStartTagWithTrailingSolidus,
					forma.ErrNonVoidHTMLElementStartTagWithTrailingSolidus,
				},
			},
		},
		"tag space": {
			"<p\u00a0a\u2003=\u2003b></p>",
			&forma.Dialect{TagSpace: unicode.IsSpace}, &forma.Dialect{},
			parsed{"<p a></>", nil},
		},
		"directives": {
			`<p x- x-:a x-[b on:click="{ go }" on:key="go"></p><pre><i x-></i></pre>`,
			directives, &forma.Dialect{Expressions: directives.Expressions},
			parsed{`<p x- x-:a x-[b on:click={ go } on:key></><pre><i x-></></>`, []forma.ErrorCode{
				forma.ErrMissingDirectiveName, forma.ErrMissingDirectiveName,
				forma.ErrMissingDynamicArgumentEnd, forma.ErrInvalidDirectiveValue,
			}},
		},
	})
}
