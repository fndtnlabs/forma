package forma_test

import (
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"

	"github.com/fndtnlabs/forma"
)

const (
	divergencesPath = "conformance/divergences.txt"
	unexplained     = "unexplained"

	doctypeIdentifiersSkippedCode = "invalid-character-sequence-after-doctype-name"
)

var doctypeIdentifierKeyword = regexp.MustCompile(
	`(?i)<!doctype[\t\n\f\r ]*[^\t\n\f\r >]+[\t\n\f\r ]+(public|system)`,
)

type tokenizerSuite struct {
	Tests []tokenizerTest `json:"tests"`
}

type tokenizerTest struct {
	Description   string           `json:"description"`
	Input         string           `json:"input"`
	Output        []any            `json:"output"`
	InitialStates []string         `json:"initialStates"`
	LastStartTag  string           `json:"lastStartTag"`
	Errors        []tokenizerError `json:"errors"`
	DoubleEscaped bool             `json:"doubleEscaped"`
}

type tokenizerError struct {
	Code string `json:"code"`
}

func TestTokenizerConformance(t *testing.T) {
	t.Parallel()

	listed := readDivergences(t)
	found := tokenizerDivergences(t)

	if *update {
		writeDivergences(t, listed, found)

		return
	}

	for key, description := range found {
		reason, ok := listed[key]
		if !ok || reason == unexplained {
			t.Errorf("%s (%s) diverges and is not listed in %s with a reason", key, description,
				divergencesPath)
		}
	}

	for key := range listed {
		if _, ok := found[key]; !ok {
			t.Errorf("%s is listed in %s but passes", key, divergencesPath)
		}
	}
}

func tokenizerDivergences(tb testing.TB) map[string]string {
	tb.Helper()

	found := map[string]string{}

	for _, file := range testdataPaths(tb, "conformance/tokenizer/*.test") {
		var suite tokenizerSuite

		err := json.Unmarshal([]byte(readTestdata(tb, file)), &suite)
		if err != nil {
			tb.Fatal(err)
		}

		for index := range suite.Tests {
			test := &suite.Tests[index]
			for _, kind := range runTokenizerTest(test) {
				found[fmt.Sprintf("%s#%d %s", path.Base(file), index, kind)] = test.Description
			}
		}
	}

	return found
}

func runTokenizerTest(test *tokenizerTest) []string {
	states := test.InitialStates
	if len(states) == 0 {
		states = []string{"Data state"}
	}

	input, want := test.Input, test.Output
	if test.DoubleEscaped {
		input = unescapeCodePoints(input)
		want = unescapeTokens(want)
	}

	input = strings.ReplaceAll(strings.ReplaceAll(input, "\r\n", "\n"), "\r", "\n")
	want = expectedTokens(want)
	codes := expectedCodes(test.Errors)
	untokenizedIdentifiers := doctypeIdentifierKeyword.MatchString(input)

	if untokenizedIdentifiers {
		want = withoutDoctypeIdentifiers(want)
	}

	var divergences []string

	for _, state := range states {
		got, ok := forma.Tokenize(input, state, test.LastStartTag)
		if !ok {
			continue
		}

		name := strings.ReplaceAll(strings.TrimSuffix(state, " state"), " ", "")
		if !reflect.DeepEqual(append([]any{}, got.Tokens...), want) {
			divergences = append(divergences, name+" tokens")
		}

		if errorsDiverge(test, input, got.Codes, codes, untokenizedIdentifiers) {
			divergences = append(divergences, name+" errors")
		}
	}

	return divergences
}

func errorsDiverge(
	test *tokenizerTest, input string, got, want []string, untokenizedIdentifiers bool,
) bool {
	reported := slices.DeleteFunc(slices.Clone(got), func(code string) bool {
		return untokenizedIdentifiers && code == doctypeIdentifiersSkippedCode &&
			!slices.Contains(want, code)
	})
	expected := slices.DeleteFunc(slices.Clone(want), func(code string) bool {
		return !slices.Contains(got, code) &&
			(untokenizedIdentifiers && isDoctypeIdentifierCode(code) ||
				inputStreamCodeApplies(test, input, code))
	})

	return !slices.Equal(reported, expected)
}

func isDoctypeIdentifierCode(code string) bool {
	switch code {
	case "abrupt-doctype-public-identifier", "abrupt-doctype-system-identifier", "eof-in-doctype",
		"missing-doctype-public-identifier", "missing-doctype-system-identifier",
		"missing-quote-before-doctype-public-identifier",
		"missing-quote-before-doctype-system-identifier",
		"missing-whitespace-after-doctype-public-keyword",
		"missing-whitespace-after-doctype-system-keyword",
		"missing-whitespace-between-doctype-public-and-system-identifiers",
		"unexpected-character-after-doctype-system-identifier":
		return true
	default:
		return false
	}
}

func withoutDoctypeIdentifiers(tokens []any) []any {
	result := make([]any, 0, len(tokens))

	for _, token := range tokens {
		if fields, ok := token.([]any); ok && fields[0] == "DOCTYPE" {
			token = []any{fields[0], fields[1], nil, nil}
		}

		result = append(result, token)
	}

	return result
}

func inputStreamCodeApplies(test *tokenizerTest, input, code string) bool {
	switch code {
	case "control-character-in-input-stream":
		return strings.ContainsFunc(input, isControlCharacter)
	case "noncharacter-in-input-stream":
		return strings.ContainsFunc(input, isNoncharacter)
	case "surrogate-in-input-stream":
		return test.DoubleEscaped && hasLoneSurrogate(test.Input)
	default:
		return false
	}
}

func isControlCharacter(point rune) bool {
	return point < ' ' && !strings.ContainsRune("\x00\t\n\f\r", point) ||
		point >= 0x7f && point <= 0x9f
}

func isNoncharacter(point rune) bool {
	return point >= 0xfdd0 && point <= 0xfdef || point&0xfffe == 0xfffe
}

func hasLoneSurrogate(text string) bool {
	for index := 0; index < len(text); index++ {
		point, escaped := codePointAt(text, index)
		if !escaped || !utf16.IsSurrogate(point) {
			continue
		}

		low, lowEscaped := codePointAt(text, index+len(`\uHHHH`))
		if point >= 0xdc00 || !lowEscaped ||
			utf16.DecodeRune(point, low) == unicode.ReplacementChar {
			return true
		}

		index += 2*len(`\uHHHH`) - 1
	}

	return false
}

func expectedCodes(errors []tokenizerError) []string {
	codes := make([]string, 0, len(errors))
	for _, expected := range errors {
		codes = append(codes, expected.Code)
	}

	slices.Sort(codes)

	return slices.Compact(codes)
}

func expectedTokens(tokens []any) []any {
	result := make([]any, 0, len(tokens))

	for _, current := range tokens {
		fields, ok := current.([]any)
		if ok && fields[0] == "DOCTYPE" {
			fields = fields[:len(fields)-1]
		}

		result = append(result, fields)
	}

	return result
}

func unescapeTokens(tokens []any) []any {
	result := make([]any, 0, len(tokens))

	for _, current := range tokens {
		result = append(result, unescapeValue(current))
	}

	return result
}

func unescapeValue(value any) any {
	switch current := value.(type) {
	case string:
		return unescapeCodePoints(current)
	case []any:
		return unescapeTokens(current)
	case map[string]any:
		result := map[string]any{}
		for name, inner := range current {
			result[unescapeCodePoints(name)] = unescapeValue(inner)
		}

		return result
	default:
		return value
	}
}

func unescapeCodePoints(text string) string {
	var result strings.Builder

	for index := 0; index < len(text); {
		point, ok := codePointAt(text, index)
		if !ok {
			result.WriteByte(text[index])
			index++

			continue
		}

		index += len(`\uHHHH`)

		if low, ok := codePointAt(text, index); ok && utf16.IsSurrogate(point) {
			point = utf16.DecodeRune(point, low)
			index += len(`\uHHHH`)
		}

		result.WriteRune(point)
	}

	return result.String()
}

func codePointAt(text string, index int) (rune, bool) {
	if !strings.HasPrefix(text[index:], `\u`) || len(text) < index+len(`\uHHHH`) {
		return 0, false
	}

	value, err := strconv.ParseInt(text[index+len(`\u`):index+len(`\uHHHH`)], 16, 32)
	if err != nil || value > unicode.MaxRune {
		return 0, false
	}

	return rune(value), true
}

func readDivergences(tb testing.TB) map[string]string {
	tb.Helper()

	listed := map[string]string{}

	for line := range strings.Lines(readTestdata(tb, divergencesPath)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		test, rest, _ := strings.Cut(line, " ")
		state, rest, _ := strings.Cut(rest, " ")

		kind, reason, ok := strings.Cut(rest, " ")
		if !ok || reason == "" {
			tb.Fatalf("divergence %q has no reason", line)
		}

		listed[test+" "+state+" "+kind] = reason
	}

	return listed
}

func writeDivergences(tb testing.TB, listed, found map[string]string) {
	tb.Helper()

	keys := make([]string, 0, len(found))
	for key := range found {
		keys = append(keys, key)
	}

	slices.SortFunc(keys, compareDivergences)

	var result strings.Builder

	for line := range strings.Lines(readTestdata(tb, divergencesPath)) {
		if !strings.HasPrefix(line, "#") {
			break
		}

		result.WriteString(line)
	}

	for _, key := range keys {
		reason, ok := listed[key]
		if !ok {
			reason = unexplained
		}

		fmt.Fprintf(&result, "%s %s\n", key, reason)
	}

	writeTestdata(tb, divergencesPath, result.String())
}

func compareDivergences(left, right string) int {
	leftFile, leftRest, _ := strings.Cut(left, "#")
	rightFile, rightRest, _ := strings.Cut(right, "#")

	if leftFile != rightFile {
		return strings.Compare(leftFile, rightFile)
	}

	leftIndex, _, _ := strings.Cut(leftRest, " ")
	rightIndex, _, _ := strings.Cut(rightRest, " ")
	leftNumber, _ := strconv.Atoi(leftIndex)
	rightNumber, _ := strconv.Atoi(rightIndex)

	if leftNumber != rightNumber {
		return leftNumber - rightNumber
	}

	return strings.Compare(left, right)
}
