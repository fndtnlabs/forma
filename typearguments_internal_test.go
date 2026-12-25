package forma

import (
	"strings"
	"testing"
)

func TestTypeArgumentsEndTheSameWhenReadAgain(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		strings.Repeat("a<b[c, (d?: e) => f<g>], ", 40) + "h" + strings.Repeat(">", 17) +
			strings.Repeat(" >", 30),
		strings.Repeat("a<b extends c ? {d: e<f>} : g<", 40) + "h" + strings.Repeat(">> ", 40),
		strings.Repeat("a<(b, ", 40) + "c" + strings.Repeat(")>>", 40),
	} {
		shared := newBuilder(text, Astro())

		for start := range len(text) {
			if text[start] != '<' {
				continue
			}

			end, closed := readTypeArguments(shared, start)
			if want, closes := readTypeArguments(newBuilder(text, Astro()), start); end != want ||
				closed != closes {
				t.Errorf(
					"from %d of %.20q: %d, %v, want %d, %v",
					start,
					text,
					end,
					closed,
					want,
					closes,
				)
			}
		}
	}
}

func readTypeArguments(b *builder, start int) (int, bool) {
	scanner := b.codeScanner()
	scanner.Reset(start)
	scanner.Scan()

	return b.typeListEnd(scanner, false)
}
