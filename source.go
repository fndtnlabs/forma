package forma

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

func (b *builder) trimmed(code Span, isSpace func(rune) bool) Span {
	left := strings.TrimLeftFunc(b.slice(code), isSpace)
	start := code.End - len(left)

	return Span{start, start + len(strings.TrimRightFunc(left, isSpace))}
}

func (b *builder) header(code Span, isSpace func(rune) bool) Span {
	header := b.trimmed(code, isSpace)
	if header.Start == header.End {
		return Span{code.Start, code.Start}
	}

	return header
}

func (b *builder) spaceWidth(offset int, isSpace func(rune) bool) int {
	if offset >= len(b.source) {
		return 0
	}

	character, width := utf8.DecodeRuneInString(b.source[offset:])
	if !isSpace(character) {
		return 0
	}

	return width
}

func (b *builder) afterSpace(offset int, isSpace func(rune) bool) int {
	for width := b.spaceWidth(offset, isSpace); width > 0; width = b.spaceWidth(offset, isSpace) {
		offset += width
	}

	return offset
}

func isBlank(text string) bool {
	return strings.TrimFunc(text, jsscan.IsSpace) == ""
}

func (b *builder) slice(span Span) string {
	return b.source[span.Start:span.End]
}

func (b *builder) scanWhile(from, end int, accept func(character byte) bool) int {
	for from < end && accept(b.source[from]) {
		from++
	}

	return from
}

func isSpace(character byte) bool {
	return character <= ' ' && uint64(spaceBits)>>character&1 != 0
}

func isLetter(character byte) bool {
	return 'a' <= character && character <= 'z' || 'A' <= character && character <= 'Z'
}

func isDigit(character byte) bool {
	return '0' <= character && character <= '9'
}

func isHexDigit(character byte) bool {
	return isDigit(character) || 'a' <= character && character <= 'f' ||
		'A' <= character && character <= 'F'
}

func isAlphanumeric(character byte) bool {
	return isLetter(character) || isDigit(character)
}

func oneOf(name string, names ...string) bool {
	return slices.Contains(names, name)
}

func asciiLower(name string) string {
	for index := range len(name) {
		if 'A' <= name[index] && name[index] <= 'Z' {
			lower := []byte(name)
			for rest := index; rest < len(lower); rest++ {
				lower[rest] = lowerByte(lower[rest])
			}

			return string(lower)
		}
	}

	return name
}

func asciiEqualFold(left, right string) bool {
	if len(left) != len(right) {
		return false
	}

	for index := range len(left) {
		if lowerByte(left[index]) != lowerByte(right[index]) {
			return false
		}
	}

	return true
}

func lowerByte(character byte) byte {
	if 'A' <= character && character <= 'Z' {
		return character + 'a' - 'A'
	}

	return character
}
