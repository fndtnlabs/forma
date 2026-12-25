// Package jsscan splits JavaScript and TypeScript source into tokens without evaluating them.
package jsscan

import (
	"strings"
	"unicode/utf8"
)

const rescannedLength = 256

type Kind int

const (
	EOF Kind = iota
	Identifier
	PrivateName
	Keyword
	Number
	String
	Template
	TemplateHead
	TemplateMiddle
	TemplateTail
	RegExp
	Punctuator
)

type Scanner struct {
	text         string
	pos          int
	from         int
	start        int
	end          int
	kind         Kind
	blockComment commentClose
	lineComment  commentClose
	long         map[int]token
}

type token struct {
	kind  Kind
	start int
	end   int
}

type commentClose struct {
	from int
	at   int
}

func New(text string) *Scanner {
	return &Scanner{text: text}
}

func (s *Scanner) Reset(pos int) {
	s.pos = min(max(pos, 0), len(s.text))
}

func (s *Scanner) Scan() Kind {
	from := s.pos
	s.from = from
	start := s.skipTrivia(from)

	if known, ok := s.long[start]; ok {
		s.start = known.start

		return s.finish(known.kind, known.end)
	}

	s.start = start
	kind := s.scanToken(start)

	if s.end-from > rescannedLength {
		s.remember(from, s.CommentEnd(spaceEnd(s.text, from)))
	}

	return kind
}

func (s *Scanner) RescanRegExp() Kind {
	if s.kind != Punctuator || s.text[s.start] != '/' {
		return s.kind
	}

	return s.finish(RegExp, regExpEnd(s.text, s.start+1))
}

func (s *Scanner) RescanTemplate() Kind {
	if s.kind != Punctuator || s.text[s.start] != '}' {
		return s.kind
	}

	return s.template(s.start+1, TemplateMiddle, TemplateTail)
}

func (s *Scanner) Start() int {
	return s.start
}

func (s *Scanner) End() int {
	return s.end
}

func (s *Scanner) Text() string {
	return s.text[s.start:s.end]
}

func (s *Scanner) TriviaEnd(pos int) int {
	for {
		start := spaceEnd(s.text, pos)

		pos = s.CommentEnd(start)
		if pos == start {
			return start
		}
	}
}

func (s *Scanner) CommentEnd(pos int) int {
	switch {
	case strings.HasPrefix(s.text[pos:], "//"):
		return s.lineComment.after(pos+len("//"), func(from int) int {
			return lineCommentEnd(s.text, from)
		})
	case strings.HasPrefix(s.text[pos:], "/*"):
		return min(s.blockComment.after(pos+len("/*"), func(from int) int {
			return blockCommentClose(s.text, from)
		})+len("*/"), len(s.text))
	default:
		return pos
	}
}

func (s *Scanner) FollowsLineBreak() bool {
	return strings.ContainsAny(s.text[s.from:s.start], lineBreaks)
}

func (s *Scanner) remember(positions ...int) {
	if s.long == nil {
		s.long = map[int]token{}
	}

	for _, position := range positions {
		s.long[position] = token{kind: s.kind, start: s.start, end: s.end}
	}
}

func (s *Scanner) skipTrivia(pos int) int {
	for {
		if _, ok := s.long[pos]; ok {
			return pos
		}

		start := spaceEnd(s.text, pos)

		pos = s.CommentEnd(start)
		if pos == start {
			return start
		}
	}
}

func (c *commentClose) after(from int, find func(from int) int) int {
	if from < c.from || from > c.at {
		c.from, c.at = from, find(from)
	}

	return c.at
}

func (s *Scanner) scanToken(start int) Kind {
	text := s.text

	if start == len(text) {
		return s.finish(EOF, start)
	}

	character := text[start]

	switch {
	case isASCIIIdentifierStart(character):
		return s.word(identifierEnd(text, start+1))
	case isDigit(character), character == '.' && isDigit(byteAt(text, start+1)):
		return s.finish(Number, numberEnd(text, start))
	case character == '"', character == '\'':
		return s.finish(String, stringEnd(text, start))
	case character == '`':
		return s.template(start+1, TemplateHead, Template)
	case character == '#':
		return s.privateName(start)
	case character == '\\', character >= utf8.RuneSelf:
		return s.wordOrCharacter(start)
	default:
		return s.finish(Punctuator, punctuatorEnd(text, start))
	}
}

func (s *Scanner) finish(kind Kind, end int) Kind {
	s.kind = kind
	s.end = end
	s.pos = end

	return kind
}

func (s *Scanner) word(end int) Kind {
	if isReserved(s.text[s.start:end]) {
		return s.finish(Keyword, end)
	}

	return s.finish(Identifier, end)
}

func (s *Scanner) privateName(i int) Kind {
	if identifierStartLen(s.text, i+1) == 0 {
		return s.finish(Punctuator, i+1)
	}

	return s.finish(PrivateName, identifierEnd(s.text, i+1))
}

func (s *Scanner) wordOrCharacter(pos int) Kind {
	if identifierStartLen(s.text, pos) > 0 {
		return s.word(identifierEnd(s.text, pos))
	}

	_, size := utf8.DecodeRuneInString(s.text[pos:])

	return s.finish(Punctuator, pos+size)
}

func (s *Scanner) template(start int, open, closed Kind) Kind {
	end, substitution := templateEnd(s.text, start)
	if substitution {
		return s.finish(open, end)
	}

	return s.finish(closed, end)
}
