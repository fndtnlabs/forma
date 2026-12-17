package forma

import (
	"slices"
	"strings"
)

type Tokenized struct {
	Tokens []any
	Codes  []string
}

func Tokenize(source, state, lastStartTag string) (*Tokenized, bool) {
	content, ok := initialStates()[state]
	if !ok {
		return nil, false
	}

	var tokens []any

	if content.rawEnd != "" {
		content.rawEnd = lastStartTag
	}

	parser := newBuilder(source, &Dialect{Names: Fold, Content: htmlContent, BrowserRepairs: true})
	parser.reportNulls()

	for next := parser.next(content); next.kind != tokenEOF; next = parser.next(content) {
		tokens = appendToken(tokens, parser.source, &next)

		if next.kind == tokenEnd {
			content = initialStates()["Data state"]
		}
	}

	codes := make([]string, 0, len(parser.errors))
	for _, found := range parser.errors {
		codes = append(codes, string(found.Code))
	}

	slices.Sort(codes)

	return &Tokenized{Tokens: tokens, Codes: slices.Compact(codes)}, true
}

func initialStates() map[string]readMode {
	return map[string]readMode{
		"Data state":        {markup: true, references: true},
		"PLAINTEXT state":   {},
		"RCDATA state":      {rawEnd: "-", references: true},
		"RAWTEXT state":     {rawEnd: "-"},
		"Script data state": {rawEnd: "-", scriptEscapes: true},
	}
}

func appendToken(tokens []any, source string, next *token) []any {
	switch next.kind {
	case tokenText:
		return appendCharacters(tokens, next.text)
	case tokenStart:
		return append(tokens, startTagToken(next))
	case tokenEnd:
		return append(tokens, []any{"EndTag", asciiLower(next.name)})
	case tokenDoctype:
		return append(tokens, []any{"DOCTYPE", doctypeName(source[next.Start:next.End]), nil, nil})
	case tokenComment:
		written := source[next.Start:next.End]
		if written == "</>" {
			return tokens
		}

		return append(tokens, []any{"Comment", commentData(written)})
	case tokenEOF, tokenExpression, tokenBlock:
	}

	return tokens
}

func appendCharacters(tokens []any, text string) []any {
	const kind = "Character"

	if characters, ok := trailingCharacters(tokens, kind); ok {
		tokens[len(tokens)-1] = []any{kind, characters + text}

		return tokens
	}

	return append(tokens, []any{kind, text})
}

func trailingCharacters(tokens []any, kind string) (string, bool) {
	if len(tokens) == 0 {
		return "", false
	}

	previous, ok := tokens[len(tokens)-1].([]any)
	if !ok || previous[0] != kind {
		return "", false
	}

	data, ok := previous[1].(string)

	return data, ok
}

func startTagToken(next *token) []any {
	attributes := map[string]any{}

	for _, attribute := range next.attributes {
		name := asciiLower(attribute.Name)
		if _, seen := attributes[name]; !seen {
			attributes[name] = attribute.Value
		}
	}

	if next.selfClosing {
		return []any{"StartTag", asciiLower(next.name), attributes, true}
	}

	return []any{"StartTag", asciiLower(next.name), attributes}
}

func doctypeName(written string) any {
	name := strings.TrimLeft(written[len("<!doctype"):], spaceCharacters)
	if end := strings.IndexAny(name, spaceCharacters+">"); end >= 0 {
		name = name[:end]
	}

	if name == "" {
		return nil
	}

	return asciiLower(name)
}

func commentData(written string) string {
	switch {
	case strings.HasPrefix(written, commentOpen):
		body := written[len(commentOpen):]
		if body == ">" || body == "->" {
			return ""
		}

		for _, end := range []string{commentClose, incorrectCommentClose, "--!", "--", "-"} {
			if trimmed, ok := strings.CutSuffix(body, end); ok {
				return trimmed
			}
		}

		return body
	case strings.HasPrefix(written, "<?"):
		return strings.TrimSuffix(written[1:], ">")
	default:
		return strings.TrimSuffix(written[2:], ">")
	}
}
