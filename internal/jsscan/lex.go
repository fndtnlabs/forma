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

func IsIDContinue(r rune) bool {
	if r == zeroWidthNonJoiner || r == zeroWidthJoiner || IsIDStart(r) {
		return true
	}

	return unicode.In(
		r,
		unicode.Mn,
		unicode.Mc,
		unicode.Nd,
		unicode.Pc,
		unicode.Other_ID_Continue,
	) &&
		!unicode.In(r, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

func isLineSeparator(r rune) bool {
	return r == lineSeparator || r == paragraphSeparator
}

func lineTerminatorLen(text string, i int) int {
	c := byteAt(text, i)
	if c == '\n' || c == '\r' {
		return 1
	}

	if c < utf8.RuneSelf {
		return 0
	}

	r, size := utf8.DecodeRuneInString(text[i:])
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

func skipTrivia(text string, i int) int {
	for i < len(text) {
		c := text[i]

		switch {
		case c <= ' ' && asciiSpaces>>c&1 != 0:
			i++
		case c == '/':
			end := commentEnd(text, i)
			if end == i {
				return i
			}

			i = end
		case c >= utf8.RuneSelf:
			size := spaceLen(text, i)
			if size == 0 {
				return i
			}

			i += size
		default:
			return i
		}
	}

	return i
}

func commentEnd(text string, i int) int {
	switch byteAt(text, i+len("/")) {
	case '/':
		return lineCommentEnd(text, i+len("//"))
	case '*':
		end := strings.Index(text[i+len("/*"):], "*/")
		if end < 0 {
			return len(text)
		}

		return i + len("/*") + end + len("*/")
	default:
		return i
	}
}

func lineCommentEnd(text string, i int) int {
	for i < len(text) {
		c := text[i]
		if c == '\n' || c == '\r' {
			return i
		}

		if c < utf8.RuneSelf {
			i++

			continue
		}

		r, size := utf8.DecodeRuneInString(text[i:])
		if isLineSeparator(r) {
			return i
		}

		i += size
	}

	return i
}

func identifierStartLen(text string, i int) int {
	if i >= len(text) {
		return 0
	}

	if isASCIIIdentifierStart(text[i]) {
		return 1
	}

	return unicodeLen(text, i, IsIDStart)
}

func identifierPartLen(text string, i int) int {
	if i >= len(text) {
		return 0
	}

	if isASCIIIdentifierPart(text[i]) {
		return 1
	}

	return unicodeLen(text, i, IsIDContinue)
}

func unicodeLen(text string, i int, valid func(rune) bool) int {
	r, size := utf8.DecodeRuneInString(text[i:])
	if r == '\\' {
		r, size = unicodeEscape(text[i:])
		if r == '$' || r == '_' {
			return size
		}
	} else if r < utf8.RuneSelf {
		return 0
	}

	if size == 0 || !valid(r) {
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

func identifierEnd(text string, i int) int {
	for i < len(text) && isASCIIIdentifierPart(text[i]) {
		i++
	}

	for {
		size := identifierPartLen(text, i)
		if size == 0 {
			return i
		}

		i += size
	}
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

func numberEnd(text string, i int) int {
	if text[i] != '0' {
		return decimalEnd(text, i)
	}

	next := byteAt(text, i+len("0"))

	if digit := radixDigit(next); digit != nil {
		return bigIntEnd(text, whileEnd(text, i+len("0x"), digit))
	}

	if !isDigit(next) {
		return decimalEnd(text, i)
	}

	end := whileEnd(text, i, isOctalDigit)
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

func fractionEnd(text string, i int) (int, bool) {
	integer := true

	if byteAt(text, i) == '.' {
		i = whileEnd(text, i+len("."), isDigitOrSeparator)
		integer = false
	}

	if byteAt(text, i)|asciiCaseBit != 'e' {
		return i, integer
	}

	i += len("e")
	if c := byteAt(text, i); c == '+' || c == '-' {
		i += len("+")
	}

	return whileEnd(text, i, isDigitOrSeparator), false
}

func bigIntEnd(text string, i int) int {
	if byteAt(text, i) != 'n' {
		return i
	}

	return i + len("n")
}

func stringEnd(text string, i int) int {
	quote := text[i]

	for i++; i < len(text); i++ {
		switch text[i] {
		case quote:
			return i + 1
		case '\n', '\r':
			return i
		case '\\':
			if strings.HasPrefix(text[i+1:], "\r\n") {
				i++
			}

			i++
		default:
		}
	}

	return len(text)
}

func templateEnd(text string, i int) (int, bool) {
	for ; i < len(text); i++ {
		switch text[i] {
		case '`':
			return i + 1, false
		case '$':
			if byteAt(text, i+1) == '{' {
				return i + len("${"), true
			}
		case '\\':
			i++
		default:
		}
	}

	return len(text), false
}

func regExpEnd(text string, i int) int {
	inClass := false

	for ; i < len(text); i++ {
		switch c := text[i]; {
		case lineTerminatorLen(text, i) > 0:
			return i
		case c == '\\' && lineTerminatorLen(text, i+1) == 0:
			i++
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			return flagsEnd(text, i+len("/"))
		default:
		}
	}

	return len(text)
}

func flagsEnd(text string, i int) int {
	for byteAt(text, i) != '\\' {
		size := identifierPartLen(text, i)
		if size == 0 {
			break
		}

		i += size
	}

	return i
}

func punctuatorEnd(text string, i int) int {
	rest := text[i:]

	switch rest[0] {
	case '(', ')', '{', '}', '[', ']', ';', ',', ':', '~', '@':
		return i + 1
	case '=', '!':
		if strings.HasPrefix(rest, "=>") {
			return i + len("=>")
		}

		return whileEnd(text[:min(i+len("!=="), len(text))], i+1, isEquals)
	case '.':
		if strings.HasPrefix(rest, "...") {
			return i + len("...")
		}

		return i + len(".")
	case '?':
		if strings.HasPrefix(rest, "?.") && !isDigit(byteAt(rest, len("?."))) {
			return i + len("?.")
		}
	default:
	}

	return operatorEnd(text, i, rest[0])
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
