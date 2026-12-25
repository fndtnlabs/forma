package forma_test

import (
	"strings"
	"testing"
	"time"

	"github.com/fndtnlabs/forma"
)

const (
	linearGrowth   = 16
	linearSlack    = 4
	linearAttempts = 10
)

//nolint:paralleltest // timings need the machine to themselves
func TestParseTimeGrowsLinearly(t *testing.T) {
	tests := []struct {
		name    string
		dialect func() *forma.Dialect
		size    int
		source  func(size int) string
	}{
		{"open elements", forma.HTML, 500, func(size int) string {
			return strings.Repeat("<div>", size)
		}},
		{"cells outside a table", forma.HTML, 500, func(size int) string {
			return strings.Repeat("<b>", size) + strings.Repeat("<td></td>", size)
		}},
		{"open forms", forma.HTML, 500, func(size int) string {
			return strings.Repeat("<form>", size)
		}},
		{"list items below open elements", forma.HTML, 500, func(size int) string {
			return strings.Repeat("<b>", size) + strings.Repeat("<li></li>", size)
		}},
		{"paragraph outside a scope", forma.HTML, 500, func(size int) string {
			return "<p><object>" + strings.Repeat("<b><div></div>", size)
		}},
		{"elements a browser closed", forma.HTML, 500, func(size int) string {
			return "<p>" + strings.Repeat("<b>", size) + strings.Repeat("<hr>", size)
		}},
		{"end tags without an open element", forma.HTML, 500, func(size int) string {
			return strings.Repeat("<div>", size) + strings.Repeat("</b>", size)
		}},
		{"attributes of an integration point", forma.HTML, 2000, func(size int) string {
			return "<math><annotation-xml" + strings.Repeat(" a", size) + ">" +
				strings.Repeat("<c/>", size)
		}},
		{"directives", forma.Vue, 2000, func(size int) string {
			return "<template><a" + strings.Repeat(" :b", size) + "></a></template>"
		}},
		{"open type arguments", forma.Astro, 250, func(size int) string {
			return strings.Repeat("{a<b<", size)
		}},
		{"space in a member name", forma.Astro, 2000, func(size int) string {
			return "<A" + strings.Repeat(" .b", size) + "/>"
		}},
		{"open type parameters", forma.Astro, 500, func(size int) string {
			return "{a(" + strings.Repeat("<b extends {", size)
		}},
		{"type parameters without a function", forma.Astro, 250, func(size int) string {
			return strings.Repeat("{a(<b extends c<d>>", size)
		}},
		{"open template types", forma.Astro, 250, func(size int) string {
			return "{" + strings.Repeat("a<`${", size)
		}},
		{"open type arguments of tags", forma.Astro, 500, func(size int) string {
			return strings.Repeat("<A<b<c>", size)
		}},
		{"nested type arguments before a name", forma.Astro, 500, func(size int) string {
			return "{" + strings.Repeat("a<", size) + "b" + strings.Repeat("> ", size) + "c}"
		}},
		{"type arguments behind a comment", forma.Astro, 500, func(size int) string {
			return strings.Repeat("{a<b,<br /*>}", size) + "*/" + strings.Repeat("b,", size)
		}},
		{"type arguments before a long space", forma.Astro, 500, func(size int) string {
			return strings.Repeat(
				"{a<b,<br /*>}",
				size,
			) + "*/> >" + strings.Repeat(
				" ",
				20*size,
			) + "c"
		}},
		{"open fragments", forma.Astro, 500, func(size int) string {
			return strings.Repeat("<><b/>", size)
		}},
		{"markup in expressions below open elements", forma.Astro, 500, func(size int) string {
			return strings.Repeat("<b>", size) + strings.Repeat("{<i/>}", size)
		}},
		{"open Svelte elements", forma.Svelte, 500, func(size int) string {
			return strings.Repeat("<div>", size)
		}},
		{"slots below open elements", forma.Svelte, 500, func(size int) string {
			return strings.Repeat("<b>", size) + strings.Repeat("<slot></slot>", size)
		}},
		{"text in open blocks", forma.Svelte, 500, func(size int) string {
			return strings.Repeat("{#if a}b", size)
		}},
		{"block end tags without an open block", forma.Svelte, 500, func(size int) string {
			return strings.Repeat("{#if a}", size) + strings.Repeat("{/key}", size)
		}},
		{"Svelte branches", forma.Svelte, 500, func(size int) string {
			return "{#if a}" + strings.Repeat("{:else if b}", size) + "{/if}"
		}},
		{"constants in an element with attributes", forma.Svelte, 2000, func(size int) string {
			return "<div" + strings.Repeat(" {...a}", size) + " slot=b>" +
				strings.Repeat("{@const c = d}", size) + "</div>"
		}},
		{"block headers with an open pattern", forma.Svelte, 500, func(size int) string {
			return strings.Repeat("{#await a then /[}", size)
		}},
		{"Angular branches", forma.Angular, 500, func(size int) string {
			return "@if (a) {}" + strings.Repeat("@else if (b) {}", size)
		}},
		{"switch cases", forma.Angular, 500, func(size int) string {
			return "@switch (a) {" + strings.Repeat("@case (b) {}", size) + "}"
		}},
		{"braces that close no block", forma.Angular, 500, func(size int) string {
			return strings.Repeat("<div>", size) + strings.Repeat("}", size)
		}},
		{"interpolated attributes of open elements", forma.Angular, 500, func(size int) string {
			return strings.Repeat(`<b c="{{d}}">`, size)
		}},
		{"interpolations in escapable text", forma.Angular, 1000, func(size int) string {
			return "<textarea>" + strings.Repeat("{{a}}", size) + "</textarea>"
		}},
		{"open interpolations between references", forma.Angular, 500, func(size int) string {
			return "<textarea>" + strings.Repeat("{{a&amp;", size) + "</textarea>"
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			small, large := test.source(test.size), test.source(test.size*linearGrowth)

			for range linearAttempts {
				limit := parseTime(small, test.dialect(), linearGrowth) * linearSlack
				if parseTime(large, test.dialect(), 1) <= limit {
					return
				}
			}

			t.Errorf("%d times the input takes more than %d times as long",
				linearGrowth, linearGrowth*linearSlack)
		})
	}
}

func parseTime(source string, dialect *forma.Dialect, times int) time.Duration {
	start := time.Now()

	for range times {
		forma.Parse(source, dialect)
	}

	return time.Since(start)
}
