package forma_test

import (
	"testing"

	"github.com/fndtnlabs/forma"
)

func FuzzParse(f *testing.F) {
	for _, path := range goldenPaths(f) {
		f.Add(readGolden(f, path).input())
	}

	for _, path := range benchmarkPaths(f) {
		f.Add(readTestdata(f, path))
	}

	for _, dialect := range conformanceDialects() {
		for _, source := range referenceSources(f, dialect) {
			f.Add(source)
		}
	}

	f.Fuzz(func(t *testing.T, source string) {
		for _, preset := range dialects() {
			checkDocument(t, forma.Parse(source, preset()))
		}
	})
}
