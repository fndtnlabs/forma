package forma_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
)

func TestNestingTooDeep(t *testing.T) {
	t.Parallel()

	document := forma.Parse(strings.Repeat("{<a>", 2000), forma.Astro())
	checkDocument(t, document)

	if !slices.ContainsFunc(document.Errors, func(found forma.Error) bool {
		return found.Code == forma.ErrNestingTooDeep
	}) {
		t.Errorf("2000 levels report no %s", forma.ErrNestingTooDeep)
	}
}
