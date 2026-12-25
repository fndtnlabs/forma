package jsscan_test

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

type token struct {
	kind jsscan.Kind
	text string
}

func (t token) String() string {
	names := [...]string{
		"EOF", "Identifier", "PrivateName", "Keyword", "Number", "String", "Template",
		"TemplateHead", "TemplateMiddle", "TemplateTail", "RegExp", "Punctuator",
	}

	return fmt.Sprintf("%s %q", names[t.kind], t.text)
}

func scanAs(text string, want []token) []token {
	var tokens []token

	scanner := jsscan.New(text)

	for index := 0; ; index++ {
		kind := scanner.Scan()
		if kind == jsscan.EOF {
			return tokens
		}

		if index < len(want) {
			kind = rescanAs(scanner, kind, want[index].kind)
		}

		tokens = append(tokens, token{kind, scanner.Text()})
	}
}

func rescanAs(s *jsscan.Scanner, scanned, want jsscan.Kind) jsscan.Kind {
	switch want {
	case jsscan.RegExp:
		return s.RescanRegExp()
	case jsscan.TemplateMiddle, jsscan.TemplateTail:
		return s.RescanTemplate()
	case jsscan.EOF,
		jsscan.Identifier,
		jsscan.PrivateName,
		jsscan.Keyword,
		jsscan.Number,
		jsscan.String,
		jsscan.Template,
		jsscan.TemplateHead,
		jsscan.Punctuator:
	}

	return scanned
}

const (
	identifier  = jsscan.Identifier
	private     = jsscan.PrivateName
	keyword     = jsscan.Keyword
	number      = jsscan.Number
	str         = jsscan.String
	template    = jsscan.Template
	head        = jsscan.TemplateHead
	middle      = jsscan.TemplateMiddle
	tail        = jsscan.TemplateTail
	regExp      = jsscan.RegExp
	punctuation = jsscan.Punctuator
)

func TestScanPunctuation(t *testing.T) {
	t.Parallel()

	tests := []scanTest{
		{"", nil},
		{"a", []token{{identifier, "a"}}},
		{"  \t\n\r\v\f\u00a0\ufeff\u2028\u2029\u3000 x ", []token{{identifier, "x"}}},
		{
			"a // line\nb /* block\n */ c",
			[]token{{identifier, "a"}, {identifier, "b"}, {identifier, "c"}},
		},
		{"a //x\u2028b", []token{{identifier, "a"}, {identifier, "b"}}},
		{"a /* open", []token{{identifier, "a"}}},
		{"a<=b", []token{{identifier, "a"}, {punctuation, "<="}, {identifier, "b"}}},
		{"a<<b<<=c<d", []token{
			{identifier, "a"},
			{punctuation, "<<"},
			{identifier, "b"},
			{punctuation, "<<="},
			{identifier, "c"},
			{punctuation, "<"},
			{identifier, "d"},
		}},
		{"a>>>=b>>>c>>d>=e>f", []token{
			{identifier, "a"},
			{punctuation, ">>>="},
			{identifier, "b"},
			{punctuation, ">>>"},
			{identifier, "c"},
			{punctuation, ">>"},
			{identifier, "d"},
			{punctuation, ">="},
			{identifier, "e"},
			{punctuation, ">"},
			{identifier, "f"},
		}},
		{
			"a?.5:1",
			[]token{
				{
					identifier,
					"a",
				},
				{punctuation, "?"},
				{number, ".5"},
				{punctuation, ":"},
				{number, "1"},
			},
		},
		{"a?.b??c??=d?e", []token{
			{identifier, "a"},
			{punctuation, "?."},
			{identifier, "b"},
			{punctuation, "??"},
			{identifier, "c"},
			{punctuation, "??="},
			{identifier, "d"},
			{punctuation, "?"},
			{identifier, "e"},
		}},
		{"=>===!==!=!==", []token{
			{punctuation, "=>"},
			{punctuation, "==="},
			{punctuation, "!=="},
			{punctuation, "!="},
			{punctuation, "!=="},
		}},
		{"a+++b---c+=d-=e", []token{
			{identifier, "a"},
			{punctuation, "++"},
			{punctuation, "+"},
			{identifier, "b"},
			{punctuation, "--"},
			{punctuation, "-"},
			{identifier, "c"},
			{punctuation, "+="},
			{identifier, "d"},
			{punctuation, "-="},
			{identifier, "e"},
		}},
		{"**=**&&=||=&=|=^=%=*=..", []token{
			{punctuation, "**="},
			{punctuation, "**"},
			{punctuation, "&&="},
			{punctuation, "||="},
			{punctuation, "&="},
			{punctuation, "|="},
			{punctuation, "^="},
			{punctuation, "%="},
			{punctuation, "*="},
			{punctuation, "."},
			{punctuation, "."},
		}},
		{"...a@b;~c", []token{
			{punctuation, "..."},
			{identifier, "a"},
			{punctuation, "@"},
			{identifier, "b"},
			{punctuation, ";"},
			{punctuation, "~"},
			{identifier, "c"},
		}},
	}

	checkScans(t, tests)
}

func TestScanLiterals(t *testing.T) {
	t.Parallel()

	tests := []scanTest{
		{
			"0x1Fn 0o17 0B1_0n 017 019.5 08n 1_000.5e-3 1e 1.toString .5e+1 3in 1nx 1.5n 1e3n",
			[]token{
				{number, "0x1Fn"},
				{number, "0o17"},
				{number, "0B1_0n"},
				{number, "017"},
				{number, "019.5"},
				{number, "08"},
				{identifier, "n"},
				{number, "1_000.5e-3"},
				{number, "1e"},
				{number, "1."},
				{identifier, "toString"},
				{number, ".5e+1"},
				{number, "3"},
				{keyword, "in"},
				{number, "1n"},
				{identifier, "x"},
				{number, "1.5"},
				{identifier, "n"},
				{number, "1e3"},
				{identifier, "n"},
			},
		},
		{"017.5 0x 1..a", []token{
			{number, "017"},
			{number, ".5"},
			{number, "0x"},
			{number, "1."},
			{punctuation, "."},
			{identifier, "a"},
		}},
		{`'a\'b' "c\"d" 'e\` + "\r\n" + `f'`, []token{
			{str, `'a\'b'`}, {str, `"c\"d"`}, {str, "'e\\\r\nf'"},
		}},
		{"'open\nb \"x\r", []token{{str, "'open"}, {identifier, "b"}, {str, `"x`}}},
		{"'a\u2028b'", []token{{str, "'a\u2028b'"}}},
		{"`a${`b${c}`}`", []token{
			{head, "`a${"}, {head, "`b${"}, {identifier, "c"}, {tail, "}`"}, {tail, "}`"},
		}},
		{"`x${b}c${d}e` `\\`` `$`", []token{
			{head, "`x${"},
			{identifier, "b"},
			{middle, "}c${"},
			{identifier, "d"},
			{tail, "}e`"},
			{template, "`\\``"},
			{template, "`$`"},
		}},
		{"`y${{b}}`", []token{
			{head, "`y${"}, {punctuation, "{"}, {identifier, "b"}, {punctuation, "}"}, {tail, "}`"},
		}},
		{"`open ${a} \n", []token{{head, "`open ${"}, {identifier, "a"}, {tail, "} \n"}}},
		{"`open\n", []token{{template, "`open\n"}}},
		{"x = /[/]/g.test(y)", []token{
			{identifier, "x"},
			{punctuation, "="},
			{regExp, "/[/]/g"},
			{punctuation, "."},
			{identifier, "test"},
			{punctuation, "("},
			{identifier, "y"},
			{punctuation, ")"},
		}},
		{`(/\//, /=a/, a /= b / c)`, []token{
			{punctuation, "("},
			{regExp, `/\//`},
			{punctuation, ","},
			{regExp, "/=a/"},
			{punctuation, ","},
			{identifier, "a"},
			{punctuation, "/="},
			{identifier, "b"},
			{punctuation, "/"},
			{identifier, "c"},
			{punctuation, ")"},
		}},
		{"(/open\nb", []token{{punctuation, "("}, {regExp, "/open"}, {identifier, "b"}}},
		{"(/[\\]/]/g, /a\rb, /c\u2028d)", []token{
			{punctuation, "("},
			{regExp, "/[\\]/]/g"},
			{punctuation, ","},
			{regExp, "/a"},
			{identifier, "b"},
			{punctuation, ","},
			{regExp, "/c"},
			{identifier, "d"},
			{punctuation, ")"},
		}},
		{"(/[\\\n", []token{{punctuation, "("}, {regExp, "/[\\"}}},
		{"(/a/dgimsuyv)", []token{{punctuation, "("}, {regExp, "/a/dgimsuyv"}, {punctuation, ")"}}},
		{"(/open", []token{{punctuation, "("}, {regExp, "/open"}}},
		{"if (a) return this.#b in c; let undefined, of, await", []token{
			{keyword, "if"},
			{punctuation, "("},
			{identifier, "a"},
			{punctuation, ")"},
			{keyword, "return"},
			{keyword, "this"},
			{punctuation, "."},
			{private, "#b"},
			{keyword, "in"},
			{identifier, "c"},
			{punctuation, ";"},
			{keyword, "let"},
			{identifier, "undefined"},
			{punctuation, ","},
			{identifier, "of"},
			{punctuation, ","},
			{identifier, "await"},
		}},
		{"café ℘x ゛ x\u200dy _$1 ā\u0301", []token{
			{identifier, "café"},
			{identifier, "℘x"},
			{identifier, "゛"},
			{identifier, "x\u200dy"},
			{identifier, "_$1"},
			{identifier, "ā\u0301"},
		}},
		{`\u0061b a\u{62}c \u{1F600} \u0069f #\u0061 \x`, []token{
			{identifier, `\u0061b`},
			{identifier, `a\u{62}c`},
			{punctuation, `\`},
			{identifier, "u"},
			{punctuation, "{"},
			{number, "1"},
			{identifier, "F600"},
			{punctuation, "}"},
			{identifier, `\u0069f`},
			{private, `#\u0061`},
			{punctuation, `\`},
			{identifier, "x"},
		}},
		{"# #1 € \x00 \xff\xfe a", []token{
			{punctuation, "#"},
			{punctuation, "#"},
			{number, "1"},
			{punctuation, "€"},
			{punctuation, "\x00"},
			{punctuation, "\xff"},
			{punctuation, "\xfe"},
			{identifier, "a"},
		}},
	}

	checkScans(t, tests)
}

type scanTest struct {
	input string
	want  []token
}

func checkScans(t *testing.T, tests []scanTest) {
	t.Helper()

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()

			got := scanAs(test.input, test.want)
			if fmt.Sprint(got) != fmt.Sprint(test.want) {
				t.Errorf("tokens:\n got %v\nwant %v", got, test.want)
			}
		})
	}
}

func TestEscapeBounds(t *testing.T) {
	t.Parallel()

	want := []token{
		{jsscan.Punctuator, `\`},
		{jsscan.Identifier, "u"},
		{jsscan.Punctuator, "{"},
		{jsscan.Number, "110000"},
		{jsscan.Punctuator, "}"},
		{jsscan.Identifier, `\u{0000000061}`},
		{jsscan.Identifier, `\u0024a`},
		{jsscan.Identifier, `a\u005f`},
		{jsscan.PrivateName, `#\u0024`},
		{jsscan.Punctuator, `\`},
		{jsscan.Identifier, "u"},
		{jsscan.Punctuator, "{"},
		{jsscan.Number, "61"},
	}
	got := scanAs(`\u{110000} \u{0000000061} \u0024a a\u005f #\u0024 \u{61`, want)

	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("tokens:\n got %v\nwant %v", got, want)
	}
}

func TestEOF(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"", "   ", "a /* b", "a // b"} {
		scanner := jsscan.New(input)

		kind := scanner.Scan()
		for kind != jsscan.EOF {
			kind = scanner.Scan()
		}

		if scanner.Start() != len(input) || scanner.End() != len(input) ||
			scanner.Scan() != jsscan.EOF {
			t.Errorf(
				"%q: EOF at [%d, %d], want [%d, %[4]d]",
				input,
				scanner.Start(),
				scanner.End(),
				len(input),
			)
		}
	}
}

func TestReset(t *testing.T) {
	t.Parallel()

	const text = "a <b c={d}> e"

	scanner := jsscan.New(text)
	scanner.Reset(strings.Index(text, "{") + 1)

	if scanner.Scan() != jsscan.Identifier || scanner.Text() != "d" || scanner.Start() != 8 {
		t.Errorf("after Reset: %q at %d, want \"d\" at 8", scanner.Text(), scanner.Start())
	}

	scanner.Reset(len(text) + 10)

	if scanner.Scan() != jsscan.EOF || scanner.Start() != len(text) {
		t.Errorf("Reset past the end: token at %d, want EOF at %d", scanner.Start(), len(text))
	}
}

func TestRescanOnlyApplies(t *testing.T) {
	t.Parallel()

	scanner := jsscan.New("a } /")
	scanner.Scan()

	if scanner.RescanRegExp() != jsscan.Identifier ||
		scanner.RescanTemplate() != jsscan.Identifier ||
		scanner.Text() != "a" {
		t.Errorf("rescanning an identifier changed it to %q", scanner.Text())
	}

	scanner.Scan()

	if scanner.RescanRegExp() != jsscan.Punctuator || scanner.Text() != "}" {
		t.Errorf("RescanRegExp on } changed it to %q", scanner.Text())
	}

	scanner.Scan()

	if scanner.RescanTemplate() != jsscan.Punctuator || scanner.Text() != "/" {
		t.Errorf("RescanTemplate on / changed it to %q", scanner.Text())
	}
}

func FuzzScan(f *testing.F) {
	for _, seed := range []string{
		"a<=b", "`a${`b${c}`}`", "/[/]/g", `/\//`, "a?.5:1", "0x1Fn", "'\\\r\n'", "#\\u{61}",
		"x = a / b / c", "`${", "/*", "\u2028\ufeff", "é\xff",
		"/*" + strings.Repeat("a", 300) + "*/ b",
	} {
		f.Add(seed, uint64(0))
		f.Add(seed, ^uint64(0))
	}

	f.Fuzz(func(t *testing.T, text string, choices uint64) {
		scanner := jsscan.New(text)
		first := scanByChoice(t, scanner, text, choices)

		scanner.Reset(0)

		if second := scanByChoice(t, scanner, text, choices); !slices.Equal(second, first) {
			t.Errorf("a second scan gives %v, want %v", second, first)
		}
	})
}

type scanned struct {
	kind  jsscan.Kind
	start int
	end   int
}

func scanByChoice(
	t *testing.T,
	scanner *jsscan.Scanner,
	text string,
	choices uint64,
) []scanned {
	t.Helper()

	tokens := []scanned{}
	previousEnd := 0

	for range len(text) + 1 {
		kind := scanner.Scan()
		checkToken(t, scanner, text, previousEnd)

		if kind == jsscan.EOF {
			checkEOF(t, scanner, text)

			return tokens
		}

		kind = rescanByChoice(t, scanner, kind, choices)
		choices = bits.RotateLeft64(choices, -1)

		checkToken(t, scanner, text, previousEnd)
		previousEnd = scanner.End()
		tokens = append(tokens, scanned{kind: kind, start: scanner.Start(), end: previousEnd})
	}

	t.Fatalf("no EOF after %d tokens", len(text)+1)

	return nil
}

func checkEOF(t *testing.T, scanner *jsscan.Scanner, text string) {
	t.Helper()

	if scanner.Start() != len(text) || scanner.End() != len(text) {
		t.Fatalf("EOF at [%d, %d], want %d", scanner.Start(), scanner.End(), len(text))
	}
}

func rescanByChoice(
	t *testing.T,
	scanner *jsscan.Scanner,
	kind jsscan.Kind,
	choices uint64,
) jsscan.Kind {
	t.Helper()

	start := scanner.Start()

	if choices&1 != 0 {
		scanner.RescanRegExp()
		kind = scanner.RescanTemplate()
	}

	if scanner.Start() != start {
		t.Fatalf("rescan moved the start from %d to %d", start, scanner.Start())
	}

	return kind
}

func checkToken(t *testing.T, scanner *jsscan.Scanner, text string, previousEnd int) {
	t.Helper()

	start, end := scanner.Start(), scanner.End()
	if start < previousEnd || end > len(text) || (end <= start && start != len(text)) {
		t.Fatalf("token [%d, %d] after %d in %d bytes", start, end, previousEnd, len(text))
	}

	if scanner.Text() != text[start:end] {
		t.Fatalf("Text %q, want %q", scanner.Text(), text[start:end])
	}
}

func BenchmarkScan(b *testing.B) {
	const sample = `---
import Layout from "../layouts/Layout.astro";
const { title = 'Home', items = [] } = Astro.props;
const total = items.reduce((sum, item) => sum + item.price * 1.08, 0) / 100;
const pattern = /^[a-z]+(?:-[a-z]+)*$/iu, label = ` + "`${title} (${items.length})`" + `;
// helper used below
export async function load(id: string): Promise<Item | undefined> {
	/* fetch the item */
	return await fetch(` + "`/api/items/${id}`" + `).then((r) => r.ok ? r.json() : undefined);
}
---
`

	text := strings.Repeat(sample, 64)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()

	regExpStart := strings.Index(sample, "/^")
	templateStarts := []int{
		strings.Index(sample, "} ("), strings.Index(sample, "})`"), strings.Index(sample, "}`)"),
	}

	scanner := jsscan.New(text)

	for b.Loop() {
		scanner.Reset(0)

		for kind := scanner.Scan(); kind != jsscan.EOF; kind = scanner.Scan() {
			offset := scanner.Start() % len(sample)
			if offset == regExpStart {
				scanner.RescanRegExp()
			}

			if slices.Contains(templateStarts, offset) {
				scanner.RescanTemplate()
			}
		}
	}
}

func TestScanFromAnyPositionInAnyOrder(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x ", 200)
	text := "//a\n//b\na //" + long + "\n/*" + long + "*/ '" + long + "' `" + long + "`" +
		strings.Repeat(" ", 400) + "b /**/ /*" + long
	shared := jsscan.New(text)

	for range 2 {
		for start := range len(text) {
			fresh := jsscan.New(text)
			fresh.Reset(start)
			shared.Reset(start)

			want := token{fresh.Scan(), fresh.Text()}
			if got := (token{shared.Scan(), shared.Text()}); got != want ||
				shared.Start() != fresh.Start() {
				t.Fatalf("from %d: %v at %d, want %v at %d",
					start, got, shared.Start(), want, fresh.Start())
			}
		}
	}
}
