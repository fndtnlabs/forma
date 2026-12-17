package forma

import (
	"html"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

const (
	longestLegacyReference = 6
	decimal                = 10
	hexadecimal            = 16
	replacementCharacter   = "\uFFFD"
)

type referenceSite int

const (
	inText referenceSite = iota
	inAttribute
)

func (b *builder) decode(start, end int, site referenceSite) string {
	text := b.source[start:end]
	if !strings.Contains(text, "&") {
		return text
	}

	var decoded strings.Builder

	for position := start; position < end; {
		ampersand := strings.IndexByte(b.source[position:end], '&')
		if ampersand < 0 {
			decoded.WriteString(b.source[position:end])

			break
		}

		decoded.WriteString(b.source[position : position+ampersand])

		value, next := b.reference(position+ampersand, end, site)
		decoded.WriteString(value)

		position = next
	}

	return decoded.String()
}

func (b *builder) reference(start, end int, site referenceSite) (string, int) {
	if start+1 < end && b.source[start+1] == '#' {
		return b.numericReference(start, end)
	}

	nameEnd := b.scanWhile(start+1, end, isAlphanumeric)

	terminated := nameEnd < end && b.source[nameEnd] == ';'
	if terminated {
		if value, ok := b.terminatedReference(start, nameEnd); ok {
			return value, nameEnd + 1
		}
	}

	if nameEnd == start+1 {
		return "&", nameEnd
	}

	if value, next, ok := b.legacyReference(start, nameEnd, end, site); ok {
		return value, next
	}

	if terminated {
		b.report(start, nameEnd+1, ErrUnknownNamedCharacterReference)
	}

	return b.source[start:nameEnd], nameEnd
}

func (b *builder) terminatedReference(start, nameEnd int) (string, bool) {
	name := b.source[start+1 : nameEnd+1]
	if value, ok := b.rules.entities[name]; ok {
		return value, true
	}

	if value, ok := namedReference(name); ok {
		return value, true
	}

	if b.rules.strictReferences {
		b.report(start, nameEnd+1, ErrUnknownNamedCharacterReference)

		return b.source[start : nameEnd+1], true
	}

	return "", false
}

func (b *builder) legacyReference(start, nameEnd, end int, site referenceSite) (string, int, bool) {
	for next := min(nameEnd, start+1+longestLegacyReference); next > start+1; next-- {
		value, ok := namedReference(b.source[start+1 : next])
		if !ok {
			continue
		}

		if site == inAttribute && next < end &&
			(b.source[next] == '=' || isAlphanumeric(b.source[next])) {
			return b.source[start:next], next, true
		}

		b.report(start, next, ErrMissingSemicolonAfterCharacterReference)

		return value, next, true
	}

	return "", 0, false
}

func namedReference(name string) (string, bool) {
	switch name {
	case ";":
		return "", false
	case "nLt;":
		return "\u226A\u20D2", true
	case "nGt;":
		return "\u226B\u20D2", true
	default:
		reference := "&" + name
		decoded := html.UnescapeString(reference)
		tail := name[len(strings.TrimSuffix(name, ";"))-1:]

		return decoded, decoded != reference && !strings.HasSuffix(decoded, tail)
	}
}

func (b *builder) numericReference(start, end int) (string, int) {
	digits, base, isDigitOf := start+len("&#"), decimal, isDigit
	if digits < end && (b.source[digits] == 'x' || b.source[digits] == 'X') {
		digits, base, isDigitOf = digits+1, hexadecimal, isHexDigit
	}

	digitsEnd := b.scanWhile(digits, end, isDigitOf)
	if digitsEnd == digits {
		b.report(start, digitsEnd, ErrAbsenceOfDigitsInNumericCharacterReference)

		return b.source[start:digitsEnd], digitsEnd
	}

	next := digitsEnd
	if next < end && b.source[next] == ';' {
		next++
	} else {
		b.report(start, next, ErrMissingSemicolonAfterCharacterReference)
	}

	return b.codePoint(start, next, b.source[digits:digitsEnd], base), next
}

func (b *builder) codePoint(start, end int, digits string, base int) string {
	point, err := strconv.ParseUint(digits, base, 32)
	if err != nil || point > unicode.MaxRune {
		b.report(start, end, ErrCharacterReferenceOutsideUnicodeRange)

		return replacementCharacter
	}

	if code := codePointError(rune(point)); code != "" {
		b.report(start, end, code)
	}

	return html.UnescapeString("&#" + strconv.FormatUint(point, decimal) + ";")
}

func codePointError(point rune) ErrorCode {
	switch {
	case point == 0:
		return ErrNullCharacterReference
	case utf16.IsSurrogate(point):
		return ErrSurrogateCharacterReference
	case unicode.Is(unicode.Noncharacter_Code_Point, point):
		return ErrNoncharacterCharacterReference
	case unicode.IsControl(point) && point != '\t' && point != '\n' && point != '\f':
		return ErrControlCharacterReference
	default:
		return ""
	}
}
