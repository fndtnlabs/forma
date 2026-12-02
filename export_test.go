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

	b := newBuilder(source, &Dialect{Names: Fold, Content: htmlContent, BrowserRepairs: true})
	b.reportNulls()

	for next := b.next(content); next.kind != tokenEOF; next = b.next(content) {
		tokens = appendToken(tokens, b.source, &next)

		if next.kind == tokenEnd {
			content = initialStates()["Data state"]
		}
	}

	codes := make([]string, 0, len(b.errors))
	for _, found := range b.errors {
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
	default:
		return tokens
	}
}

func appendCharacters(tokens []any, text string) []any {
	const kind = "Character"

	if last := len(tokens) - 1; last >= 0 {
		if previous, ok := tokens[last].([]any); ok && previous[0] == kind {
			if characters, ok := previous[1].(string); ok {
				tokens[last] = []any{kind, characters + text}

				return tokens
			}
		}
	}

	return append(tokens, []any{kind, text})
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
