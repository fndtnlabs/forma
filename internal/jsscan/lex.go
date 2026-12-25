package jsscan

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	asciiSpaces        = uint64(1<<' ' | 1<<'\t' | 1<<'\n' | 1<<'\v' | 1<<'\f' | 1<<'\r')
	asciiCaseBit       = 'a' - 'A'
	zeroWidthNonJoiner = 0x200c
	zeroWidthJoiner    = 0x200d
	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
	byteOrderMark      = 0xfeff
	nextLine           = 0x85
	hexBase            = 16
	hexDigits          = "0123456789abcdef"
	lineBreaks         = "\n\r\u2028\u2029"
	jsxNamePunctuators = "-.:"
)

func byteAt(text string, i int) byte {
	if i >= len(text) {
		return 0
	}

	return text[i]
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isDigitOrSeparator(c byte) bool {
	return isDigit(c) || c == '_'
}

func isHexDigitOrSeparator(c byte) bool {
	lower := c | asciiCaseBit

	return isDigitOrSeparator(c) || lower >= 'a' && lower <= 'f'
}

func isOctalDigit(c byte) bool {
	return c >= '0' && c <= '7'
}

func isOctalDigitOrSeparator(c byte) bool {
	return isOctalDigit(c) || c == '_'
}

func isBinaryDigitOrSeparator(c byte) bool {
	return c == '0' || c == '1' || c == '_'
}

func isASCIIIdentifierStart(c byte) bool {
	lower := c | asciiCaseBit

	return lower >= 'a' && lower <= 'z' || c == '_' || c == '$'
}

func isASCIIIdentifierPart(c byte) bool {
	return isASCIIIdentifierStart(c) || isDigit(c)
}

func IsIDStart(r rune) bool {
	return unicode.In(r, unicode.L, unicode.Nl, unicode.Other_ID_Start) &&
		!unicode.In(r, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

func IsIDContinue(character rune) bool {
	if character == zeroWidthNonJoiner || character == zeroWidthJoiner || IsIDStart(character) {
		return true
	}

	return unicode.In(
		character,
		unicode.Mn,
		unicode.Mc,
		unicode.Nd,
		unicode.Pc,
		unicode.Other_ID_Continue,
	) &&
		!unicode.In(character, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

func isLineSeparator(r rune) bool {
	return r == lineSeparator || r == paragraphSeparator
}

func lineTerminatorLen(text string, pos int) int {
	c := byteAt(text, pos)
	if c == '\n' || c == '\r' {
		return 1
	}

	if c < utf8.RuneSelf {
		return 0
	}

	r, size := utf8.DecodeRuneInString(text[pos:])
	if !isLineSeparator(r) {
		return 0
	}

	return size
}

func IsSpace(r rune) bool {
	if r >= 0 && r < utf8.RuneSelf {
		return asciiSpaces>>r&1 != 0
	}

	return r == byteOrderMark || isLineSeparator(r) || unicode.Is(unicode.Zs, r)
}

func spaceLen(text string, i int) int {
	r, size := utf8.DecodeRuneInString(text[i:])
	if !IsSpace(r) && r != nextLine {
		return 0
	}

	return size
}

func spaceEnd(text string, pos int) int {
	for pos < len(text) {
		character := text[pos]

		switch {
		case character <= ' ' && asciiSpaces>>character&1 != 0:
			pos++
		case character >= utf8.RuneSelf:
			size := spaceLen(text, pos)
			if size == 0 {
				return pos
			}

			pos += size
		default:
			return pos
		}
	}

	return pos
}

func blockCommentClose(text string, pos int) int {
	end := strings.Index(text[pos:], "*/")
	if end < 0 {
		return len(text)
	}

	return pos + end
}

func lineCommentEnd(text string, pos int) int {
	for pos < len(text) {
		c := text[pos]
		if c == '\n' || c == '\r' {
			return pos
		}

		if c < utf8.RuneSelf {
			pos++

			continue
		}

		r, size := utf8.DecodeRuneInString(text[pos:])
		if isLineSeparator(r) {
			return pos
		}

		pos += size
	}

	return pos
}

func identifierStartLen(text string, pos int) int {
	if pos >= len(text) {
		return 0
	}

	if isASCIIIdentifierStart(text[pos]) {
		return 1
	}

	return unicodeLen(text, pos, IsIDStart)
}

func identifierPartLen(text string, pos int) int {
	if pos >= len(text) {
		return 0
	}

	if isASCIIIdentifierPart(text[pos]) {
		return 1
	}

	return unicodeLen(text, pos, IsIDContinue)
}

func unicodeLen(text string, i int, valid func(rune) bool) int {
	character, size := utf8.DecodeRuneInString(text[i:])
	if character == '\\' {
		character, size = unicodeEscape(text[i:])
		if character == '$' || character == '_' {
			return size
		}
	} else if character < utf8.RuneSelf {
		return 0
	}

	if size == 0 || !valid(character) {
		return 0
	}

	return size
}

func unicodeEscape(text string) (rune, int) {
	digits, found := strings.CutPrefix(text, `\u`)
	if !found {
		return 0, 0
	}

	if braced, found := strings.CutPrefix(digits, "{"); found {
		value, count := hexValue(braced, len(braced))
		if count == 0 || byteAt(braced, count) != '}' {
			return 0, 0
		}

		return value, len(`\u{`) + count + len("}")
	}

	value, count := hexValue(digits, len("0000"))
	if count != len("0000") {
		return 0, 0
	}

	return value, len(`\u`) + count
}

func hexValue(text string, most int) (rune, int) {
	value := 0

	for i := range min(most, len(text)) {
		c := text[i]
		if c == '_' || !isHexDigitOrSeparator(c) {
			return rune(value), i
		}

		value = value*hexBase + strings.IndexByte(hexDigits, c|asciiCaseBit)
		if value > unicode.MaxRune {
			return 0, 0
		}
	}

	return rune(value), min(most, len(text))
}

func identifierEnd(text string, pos int) int {
	for pos < len(text) && isASCIIIdentifierPart(text[pos]) {
		pos++
	}

	for {
		size := identifierPartLen(text, pos)
		if size == 0 {
			return pos
		}

		pos += size
	}
}

func JSXNameEnd(text string, pos int) int {
	for pos < len(text) {
		width := identifierPartLen(text, pos)
		if width == 0 && strings.IndexByte(jsxNamePunctuators, text[pos]) >= 0 {
			width = 1
		}

		if width == 0 {
			return pos
		}

		pos += width
	}

	return pos
}

func isReserved(word string) bool {
	switch word {
	case "break", "case", "catch", "class", "const", "continue", "debugger", "default", "delete",
		"do", "else", "enum", "export", "extends", "false", "finally", "for", "function", "if",
		"import", "in", "instanceof", "new", "null", "return", "super", "switch", "this",
		"throw", "true", "try", "typeof", "var", "void", "while", "with", "implements",
		"interface", "let", "package", "private", "protected", "public", "static", "yield":
		return true
	default:
		return false
	}
}

func whileEnd(text string, i int, accept func(byte) bool) int {
	for i < len(text) && accept(text[i]) {
		i++
	}

	return i
}

func numberEnd(text string, pos int) int {
	if text[pos] != '0' {
		return decimalEnd(text, pos)
	}

	next := byteAt(text, pos+len("0"))

	if digit := radixDigit(next); digit != nil {
		return bigIntEnd(text, whileEnd(text, pos+len("0x"), digit))
	}

	if !isDigit(next) {
		return decimalEnd(text, pos)
	}

	end := whileEnd(text, pos, isOctalDigit)
	if !isDigit(byteAt(text, end)) {
		return end
	}

	end, _ = fractionEnd(text, whileEnd(text, end, isDigit))

	return end
}

func radixDigit(c byte) func(byte) bool {
	switch c | asciiCaseBit {
	case 'x':
		return isHexDigitOrSeparator
	case 'o':
		return isOctalDigitOrSeparator
	case 'b':
		return isBinaryDigitOrSeparator
	default:
		return nil
	}
}

func decimalEnd(text string, i int) int {
	end, integer := fractionEnd(text, whileEnd(text, i, isDigitOrSeparator))
	if !integer {
		return end
	}

	return bigIntEnd(text, end)
}

func fractionEnd(text string, pos int) (int, bool) {
	integer := true

	if byteAt(text, pos) == '.' {
		pos = whileEnd(text, pos+len("."), isDigitOrSeparator)
		integer = false
	}

	if byteAt(text, pos)|asciiCaseBit != 'e' {
		return pos, integer
	}

	pos += len("e")
	if c := byteAt(text, pos); c == '+' || c == '-' {
		pos += len("+")
	}

	return whileEnd(text, pos, isDigitOrSeparator), false
}

func bigIntEnd(text string, i int) int {
	if byteAt(text, i) != 'n' {
		return i
	}

	return i + len("n")
}

func stringEnd(text string, pos int) int {
	quote := text[pos]

	for pos++; pos < len(text); pos++ {
		switch text[pos] {
		case quote:
			return pos + 1
		case '\n', '\r':
			return pos
		case '\\':
			if strings.HasPrefix(text[pos+1:], "\r\n") {
				pos++
			}

			pos++
		default:
		}
	}

	return len(text)
}

func templateEnd(text string, pos int) (int, bool) {
	for ; pos < len(text); pos++ {
		switch text[pos] {
		case '`':
			return pos + 1, false
		case '$':
			if byteAt(text, pos+1) == '{' {
				return pos + len("${"), true
			}
		case '\\':
			pos++
		default:
		}
	}

	return len(text), false
}

func regExpEnd(text string, pos int) int {
	inClass := false

	for ; pos < len(text); pos++ {
		switch character := text[pos]; {
		case lineTerminatorLen(text, pos) > 0:
			return pos
		case character == '\\' && lineTerminatorLen(text, pos+1) == 0:
			pos++
		case character == '[':
			inClass = true
		case character == ']':
			inClass = false
		case character == '/' && !inClass:
			return flagsEnd(text, pos+len("/"))
		default:
		}
	}

	return len(text)
}

func flagsEnd(text string, pos int) int {
	for byteAt(text, pos) != '\\' {
		size := identifierPartLen(text, pos)
		if size == 0 {
			break
		}

		pos += size
	}

	return pos
}

func punctuatorEnd(text string, pos int) int {
	rest := text[pos:]

	switch rest[0] {
	case '(', ')', '{', '}', '[', ']', ';', ',', ':', '~', '@':
		return pos + 1
	case '=', '!':
		if strings.HasPrefix(rest, "=>") {
			return pos + len("=>")
		}

		return whileEnd(text[:min(pos+len("!=="), len(text))], pos+1, isEquals)
	case '.':
		if strings.HasPrefix(rest, "...") {
			return pos + len("...")
		}

		return pos + len(".")
	case '?':
		if strings.HasPrefix(rest, "?.") && !isDigit(byteAt(rest, len("?."))) {
			return pos + len("?.")
		}
	default:
	}

	return operatorEnd(text, pos, rest[0])
}

func isEquals(c byte) bool {
	return c == '='
}

func operatorEnd(text string, i int, c byte) int {
	end := whileEnd(text[:min(i+maxRepeats(c), len(text))], i+1, func(next byte) bool {
		return next == c
	})

	if byteAt(text, end) == '=' && takesAssignment(c, end-i) {
		return end + len("=")
	}

	return end
}

func maxRepeats(c byte) int {
	switch c {
	case '>':
		return len(">>>")
	case '<', '&', '|', '?', '*', '+', '-':
		return len("<<")
	default:
		return len("<")
	}
}

func takesAssignment(c byte, repeats int) bool {
	switch c {
	case '+', '-':
		return repeats == len("+")
	case '?':
		return repeats == len("??")
	case '>', '<', '&', '|', '*', '%', '^', '/':
		return true
	default:
		return false
	}
}
