// Package forma is a strict parser for HTML and the markup languages built on it, such as Vue,
// Astro, Svelte and Angular templates, for tools that read and rewrite source.
//
// [Parse] never fails. It returns the tree that the source spells, not the one a browser builds,
// with byte spans on every node, and the errors found: each place where the source breaks the
// rules of the HTML tokenizer or of the dialect's compiler, leaves an element without its end
// tag, or, with [Dialect.BrowserRepairs], makes a browser restructure the markup. A [Dialect]
// holds what differs between languages; [HTML], [Vue], [Astro], [Svelte] and [Angular] return
// ready-made ones.
//
// For a tree built to the HTML standard, use golang.org/x/net/html.
package forma

import (
	"cmp"
	"slices"
)

// Parse reads source in dialect; a nil dialect is the zero [Dialect].
func Parse(source string, dialect *Dialect) *Document {
	if dialect == nil {
		dialect = &Dialect{}
	}

	parser := newBuilder(source, dialect)
	parser.reportNulls()
	parser.skipByteOrderMark()
	parser.frontmatter()
	parser.run()

	if parser.expressions.settle != nil {
		parser.expressions.settle(parser)
	}

	slices.SortStableFunc(parser.errors, func(left, right Error) int {
		return cmp.Compare(left.Start, right.Start)
	})

	return &Document{Source: source, Dialect: dialect, Roots: parser.roots, Errors: parser.errors}
}
