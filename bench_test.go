package forma_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

func benchmarkPaths(tb testing.TB) []string {
	tb.Helper()

	return testdataPaths(tb, "bench/*")
}

func TestBenchmarkSourcesParse(t *testing.T) {
	t.Parallel()

	for _, path := range benchmarkPaths(t) {
		document := forma.Parse(readTestdata(t, path), presetOf(path)())
		checkDocument(t, document)

		if len(document.Errors) > 0 {
			t.Errorf("%s has errors: %v", path, document.Errors)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	for _, path := range benchmarkPaths(b) {
		source := readTestdata(b, path)
		dialect := presetOf(path)()

		b.Run(filepath.Base(path), func(b *testing.B) {
			b.SetBytes(int64(len(source)))
			b.ReportAllocs()

			for b.Loop() {
				forma.Parse(source, dialect)
			}
		})
	}
}

func presetOf(path string) func() *forma.Dialect {
	if strings.HasSuffix(path, ".component.html") {
		return forma.Angular
	}

	switch filepath.Ext(path) {
	case ".vue":
		return forma.Vue
	case ".astro":
		return forma.Astro
	case ".svelte":
		return forma.Svelte
	default:
		return forma.HTML
	}
}
