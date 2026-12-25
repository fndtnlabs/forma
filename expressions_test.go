package forma_test

import (
	"testing"

	"github.com/fndtnlabs/forma"
)

func TestFrontmatterEnds(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		code string
		open bool
	}{
		{name: "comparison with a regular expression", code: "const a = `${b </`/.lastIndex}`;"},
		{name: "closing tag in a string", code: "const a = '</b>`';"},
		{name: "closing tag in a comment", code: "const a = `${/* </b>` */ b}`;"},
		{name: "closing tag in a template", code: "const a = `</b>${'</b>`'}`;"},
		{name: "closing tag that ends a line", code: "const a = `${(\n<b>c</b>\n)}`;"},
		{name: "two closing tags in a line", code: "const a = `${<b><i>c</i></b>}`;"},
		{name: "element that closes itself", code: "const a = `${<b/>}`;"},
		{name: "division after a brace", code: "const a = `${{ b: 1 } / c + `d`}`;"},
		{name: "division after a call", code: "const a = b() / `2`;"},
		{name: "regular expression below a closing tag", code: "const a = [<b>\n</b>,\n/[`]/];"},
		{name: "regular expression that starts a line", code: "export class A {}\n/`/.test(b)"},
		{name: "fence in a string", code: "const a = '\\\n---\\\n';"},
		{name: "fence in a comment", code: "/*\n---\n*/"},
		{name: "fence in a comment in a template", code: "const a = `${/*\n---\n*/ b}`;"},
		{name: "fence in a template", code: "const a = `\n---\n`;"},
		{name: "fence in a nested template", code: "const a = `${`\n---\n`}`;"},
		{name: "fence in a fragment in a template", code: "const a = `${(\n<>\n---\n</>\n)}`;"},
		{
			name: "fence in a nested expression",
			code: "const a = `${b({ c: `${(\n<b>\n---\n</b>\n)}` })}`;",
		},
		{
			name: "closing tag in a template in an object",
			code: "const a = {\n  b: `${<b>c</b>}`,\n};",
			open: true,
		},
		{name: "closing tag of a fragment", code: "const a = `${<>c</>}`;", open: true},
		{
			name: "end of an open tag that starts a line",
			code: "const a = `${<A\n  b=\"c\"\n/>}`;",
			open: true,
		},
		{
			name: "end of an open tag after a brace",
			code: "const a = b ? <A c={d}/> : `e\nf`;",
			open: true,
		},
		{name: "regular expression after a keyword", code: "const a = typeof /`/;", open: true},
		{name: "regular expression after a condition", code: "if (a) /`/.test(b);", open: true},
		{name: "closing tag in a nested template", code: "const a = `${`${<b>c</b>}`}`;", open: true},
		{
			name: "closing tag in a nested expression",
			code: "const a = `${b.map((c) => { return <b>c</b>; })}`;",
			open: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fenced := "---\n" + test.code + "\n---"
			source := fenced + "\n<p/>"

			end, errors := len(fenced), ""
			if test.open {
				end, errors = len(source), "0..3 eof-in-frontmatter \"---\"\n"
			}

			document := forma.Parse(source, forma.Astro())

			got, found := document.Roots[0].Bounds().End, errorList(document)
			if got != end || found != errors {
				t.Errorf("the frontmatter of %q ends at %d with the errors %q, want %d with %q",
					source, got, found, end, errors)
			}
		})
	}
}
