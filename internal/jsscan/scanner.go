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
	start := skipTrivia(text, s.pos)
	s.start = start

	if start == len(text) {
		return s.finish(EOF, start)
	}

	char := text[start]

	switch {
	case isASCIIIdentifierStart(char):
		return s.word(identifierEnd(text, start+1))
	case isDigit(char), char == '.' && isDigit(byteAt(text, start+1)):
		return s.finish(Number, numberEnd(text, start))
	case char == '"', char == '\'':
		return s.finish(String, stringEnd(text, start))
	case char == '`':
		return s.template(start+1, TemplateHead, Template)
	case char == '#':
		return s.privateName(start)
	case char == '\\', char >= utf8.RuneSelf:
		return s.wordOrCharacter(start)
	default:
		return s.finish(Punctuator, punctuatorEnd(text, start))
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
