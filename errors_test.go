package forma_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

func TestNestingTooDeep(t *testing.T) {
	t.Parallel()

	for name, current := range map[string]struct {
		source  string
		dialect *forma.Dialect
	}{
		"Astro markup in expressions": {strings.Repeat("{<a>", 2000), forma.Astro()},
		"Angular ICU messages":        {strings.Repeat("{a, select, b {", 2000), forma.Angular()},
	} {
		document := forma.Parse(current.source, current.dialect)
		checkDocument(t, document)

		if !slices.ContainsFunc(document.Errors, func(found forma.Error) bool {
			return found.Code == forma.ErrNestingTooDeep
		}) {
			t.Errorf("%s: 2000 levels report no %s", name, forma.ErrNestingTooDeep)
		}
	}
}
