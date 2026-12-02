// Package jsscan splits JavaScript and TypeScript source into tokens without evaluating them.
package jsscan

import "unicode/utf8"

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
	text  string
	pos   int
	start int
	end   int
	kind  Kind
}

func New(text string) *Scanner {
	return &Scanner{text: text}
}

func (s *Scanner) Reset(pos int) {
	s.pos = min(max(pos, 0), len(s.text))
}

func (s *Scanner) Scan() Kind {
	text := s.text
	i := skipTrivia(text, s.pos)
	s.start = i

	if i == len(text) {
		return s.finish(EOF, i)
	}

	c := text[i]

	switch {
	case isASCIIIdentifierStart(c):
		return s.word(identifierEnd(text, i+1))
	case isDigit(c), c == '.' && isDigit(byteAt(text, i+1)):
		return s.finish(Number, numberEnd(text, i))
	case c == '"', c == '\'':
		return s.finish(String, stringEnd(text, i))
	case c == '`':
		end, substitution := templateEnd(text, i+1)

		return s.finish(templateKind(substitution, TemplateHead, Template), end)
	case c == '#':
		return s.privateName(i)
	case c == '\\', c >= utf8.RuneSelf:
		return s.wordOrCharacter(i)
	default:
		return s.finish(Punctuator, punctuatorEnd(text, i))
	}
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

	end, substitution := templateEnd(s.text, s.start+1)

	return s.finish(templateKind(substitution, TemplateMiddle, TemplateTail), end)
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

func (s *Scanner) wordOrCharacter(i int) Kind {
	if identifierStartLen(s.text, i) > 0 {
		return s.word(identifierEnd(s.text, i))
	}

	_, size := utf8.DecodeRuneInString(s.text[i:])

	return s.finish(Punctuator, i+size)
}

func templateKind(substitution bool, open, closed Kind) Kind {
	if substitution {
		return open
	}

	return closed
}
