package forma_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const unexplained = "unexplained"

type divergence struct {
	key    string
	detail string
}

func checkDivergences(t *testing.T, path string, found []divergence) {
	t.Helper()

	reasons := readDivergences(t, path)

	if *update {
		writeDivergences(t, path, reasons, found)

		return
	}

	for _, current := range found {
		if reason := reasons[current.key]; reason == "" || reason == unexplained {
			t.Errorf("%s diverges and %s gives no reason\n%s", current.key, path, current.detail)
		}
	}

	for key := range reasons {
		if !slices.ContainsFunc(found, func(current divergence) bool {
			return current.key == key
		}) {
			t.Errorf("%s is listed in %s but does not diverge", key, path)
		}
	}
}

func readDivergences(tb testing.TB, path string) map[string]string {
	tb.Helper()

	reasons := map[string]string{}

	for line := range strings.Lines(readTestdata(tb, path)) {
		if strings.HasPrefix(line, "#") {
			continue
		}

		key, reason, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok || reason == "" {
			tb.Fatalf("%s: %q is not a key, a tab and a reason", path, line)
		}

		reasons[key] = reason
	}

	return reasons
}

func writeDivergences(tb testing.TB, path string, reasons map[string]string, found []divergence) {
	tb.Helper()

	var result strings.Builder

	for line := range strings.Lines(readTestdata(tb, path)) {
		if strings.HasPrefix(line, "#") {
			result.WriteString(line)
		}
	}

	for _, current := range found {
		reason, ok := reasons[current.key]
		if !ok {
			reason = unexplained
		}

		fmt.Fprintf(&result, "%s\t%s\n", current.key, reason)
	}

	writeTestdata(tb, path, result.String())
}
