package forma_test

import (
	"reflect"
	"testing"

	"github.com/fndtnlabs/forma"
)

func FuzzParse(f *testing.F) {
	for _, path := range goldenPaths(f) {
		f.Add(readGolden(f, path).input(f))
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
		for name, dialect := range dialects() {
			checkParse(t, source, dialect())

			if t.Failed() {
				t.Fatalf("the source fails in dialect %s", name)
			}
		}
	})
}

func checkParse(t *testing.T, source string, dialect *forma.Dialect) {
	t.Helper()

	document := forma.Parse(source, dialect)
	checkDocument(t, document)

	if !reflect.DeepEqual(forma.Parse(source, dialect), document) {
		t.Error("a second parse gives another document")
	}
}
