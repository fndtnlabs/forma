package forma

import (
	"strings"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	parenthesis  = '('
	square       = '['
	brace        = '{'
	substitution = '$'

	asyncWord = "async"
	voidWord  = "void"
)

type construct int

const (
	noConstruct construct = iota
	declared
	expressed
)

type bracket struct {
	opener    byte
	condition bool
	operand   bool
	object    bool
	members   bool
	clause    bool
	body      bool
	returns   bool
	function  construct
	class     construct
	questions int
}

type codePosition struct {
	operand    bool
	statement  bool
	label      bool
	condition  bool
	parameters bool
	prefixed   bool
	complete   bool
	named      bool
	typed      bool
	markup     bool
}

type codeTracker struct {
	at       codePosition
	previous string
	outside  bracket
	opened   []bracket
	braces   int
	function construct
}

func (t *codeTracker) track(scanner *jsscan.Scanner, kind jsscan.Kind) (jsscan.Kind, bool) {
	text := scanner.Text()
	if kind == jsscan.Punctuator && text == "}" && t.braces == 0 {
		t.skip(codePosition{})

		return kind, true
	}

	kind, next := t.advance(scanner, kind)
	next.typed = next.typed || t.at.typed && continuesType(kind, text)
	t.at, t.previous = next, scanner.Text()

	return kind, false
}

func (t *codeTracker) advance(
	scanner *jsscan.Scanner,
	kind jsscan.Kind,
) (jsscan.Kind, codePosition) {
	switch text := scanner.Text(); {
	case kind != jsscan.Punctuator:
		return kind, t.word(scanner, kind)
	case text == "}":
		return t.closeBrace(scanner)
	case (text == "/" || text == "/=") && !t.at.operand:
		return scanner.RescanRegExp(), codePosition{operand: true}
	default:
		return kind, t.punctuator(scanner, text)
	}
}

func continuesType(kind jsscan.Kind, text string) bool {
	return kind == jsscan.Identifier || text == "." || text == "|" || text == "&"
}

func (t *codeTracker) skip(end codePosition) {
	t.at, t.previous = end, ""
}

func (t *codeTracker) afterDot() bool {
	return t.previous == "." || t.previous == "?."
}

func (t *codeTracker) readsName(kind jsscan.Kind, text string) bool {
	switch {
	case t.afterDot(), t.startsMember(text):
		return isName(kind)
	case t.at.typed:
		return text == "const" || text == voidWord
	case t.at.named:
		return kind == jsscan.Identifier
	default:
		return false
	}
}

func (t *codeTracker) startsMember(text string) bool {
	around := t.around()

	switch t.previous {
	case "{", "get", "set":
		return around.object || around.members
	case asyncWord:
		return (around.object || around.members) && text != "function"
	case ",":
		return around.object
	case ";", "}", "static":
		return around.members
	default:
		return false
	}
}

func (t *codeTracker) startsStatement(scanner *jsscan.Scanner) bool {
	return t.at.statement || t.previous == "abstract" || t.at.operand && scanner.FollowsLineBreak()
}

func (t *codeTracker) word(scanner *jsscan.Scanner, kind jsscan.Kind) codePosition {
	switch {
	case kind == jsscan.EOF:
		return codePosition{}
	case kind == jsscan.TemplateHead:
		t.push(bracket{opener: substitution})

		return codePosition{}
	case t.readsName(kind, scanner.Text()):
		return codePosition{operand: true}
	case kind == jsscan.Keyword:
		return t.keyword(scanner)
	case kind == jsscan.Identifier:
		return t.identifier(scanner)
	default:
		return codePosition{operand: true}
	}
}

func (t *codeTracker) identifier(scanner *jsscan.Scanner) codePosition {
	switch scanner.Text() {
	case "is", "of":
		return codePosition{operand: !t.at.operand}
	case "as", "satisfies":
		return codePosition{operand: !t.at.operand, typed: t.at.operand}
	case asyncWord:
		return codePosition{operand: true, statement: t.startsStatement(scanner)}
	case "await":
		return codePosition{condition: t.at.condition, prefixed: true}
	default:
		return codePosition{operand: true, label: t.startsStatement(scanner)}
	}
}

func (t *codeTracker) keyword(scanner *jsscan.Scanner) codePosition {
	switch text := scanner.Text(); text {
	case "this", "true", "false", "null", "static":
		return codePosition{operand: true}
	case "if", "while", "for", "with":
		return codePosition{condition: true}
	case "else", "do", "try", "finally", "catch":
		return codePosition{statement: true}
	case "case", "default":
		t.startCase()
	case "typeof", voidWord, "delete":
		return codePosition{prefixed: true}
	case "function", "class":
		return t.construct(scanner, text)
	default:
	}

	return codePosition{}
}

func (t *codeTracker) construct(scanner *jsscan.Scanner, text string) codePosition {
	built := expressed
	if t.startsStatement(scanner) {
		built = declared
	}

	if text == "class" {
		t.around().class = built
	} else {
		t.function = built
	}

	return codePosition{operand: true, named: true}
}

func (t *codeTracker) punctuator(scanner *jsscan.Scanner, text string) codePosition {
	switch text {
	case "(":
		return t.openParenthesis()
	case ")":
		return t.closeParenthesis()
	case "{":
		return t.openBrace()
	case "[":
		t.push(bracket{opener: square})
	case "]":
		return t.closeSquare()
	case ";":
		t.around().returns = false

		return codePosition{statement: len(t.opened) == 0 || t.closes(brace)}
	case ":":
		return codePosition{statement: t.colon()}
	default:
		return t.operator(scanner, text)
	}

	return codePosition{}
}

func (t *codeTracker) operator(scanner *jsscan.Scanner, text string) codePosition {
	switch text {
	case "!", "++", "--":
		postfix := t.at.operand && !scanner.FollowsLineBreak()

		return codePosition{operand: postfix, prefixed: !postfix, complete: postfix && text != "!"}
	case "+", "-", "~":
		return codePosition{prefixed: !t.at.operand}
	case "*":
		return codePosition{operand: t.at.named, named: t.at.named}
	case "?":
		if !t.around().members {
			t.around().questions++
		}
	default:
	}

	return codePosition{}
}

func (t *codeTracker) around() *bracket {
	if len(t.opened) == 0 {
		return &t.outside
	}

	return &t.opened[len(t.opened)-1]
}

func (t *codeTracker) startCase() {
	t.around().clause, t.around().questions = true, 0
}

func (t *codeTracker) colon() bool {
	around := t.around()

	switch {
	case t.at.label:
		return true
	case t.at.parameters:
		around.returns = true

		return false
	case around.questions > 0:
		around.questions--

		return false
	case around.clause:
		around.clause = false

		return true
	default:
		around.returns = t.previous == ")"

		return false
	}
}

func (t *codeTracker) declaresTypes() bool {
	return t.function != noConstruct || t.around().class != noConstruct
}

func (b bracket) isBrace() bool {
	return b.opener == brace || b.opener == substitution
}

func (t *codeTracker) closes(opener byte) bool {
	return t.around().opener == opener
}

func (t *codeTracker) push(opened bracket) {
	t.opened = append(t.opened, opened)

	if opened.isBrace() {
		t.braces++
	}
}

func (t *codeTracker) pop() bracket {
	last := len(t.opened) - 1
	closed := t.opened[last]
	t.opened = t.opened[:last]

	if closed.isBrace() {
		t.braces--
	}

	return closed
}

func (t *codeTracker) openParenthesis() codePosition {
	t.push(bracket{opener: parenthesis, condition: t.at.condition, function: t.function})
	t.function = noConstruct

	return codePosition{}
}

func (t *codeTracker) openBrace() codePosition {
	around := t.around()
	opened := bracket{opener: brace}
	next := codePosition{}

	switch {
	case around.class != noConstruct:
		opened.operand, opened.members = around.class == expressed, true
		around.class = noConstruct
	case t.startsBlock():
		opened.operand = around.body
		next.statement = true
		around.body, around.returns = false, false
	default:
		opened.operand, opened.object = true, true
	}

	t.push(opened)

	return next
}

func (t *codeTracker) startsBlock() bool {
	return t.at.statement || t.at.operand && !t.at.typed || t.previous == "=>" ||
		t.around().returns && (strings.HasSuffix(t.previous, ">") || t.previous == voidWord)
}

func (t *codeTracker) closeBrace(scanner *jsscan.Scanner) (jsscan.Kind, codePosition) {
	closed := t.pop()
	for !closed.isBrace() {
		closed = t.pop()
	}

	if closed.opener == brace {
		return jsscan.Punctuator, codePosition{operand: closed.operand, statement: !closed.operand}
	}

	kind := scanner.RescanTemplate()
	if kind == jsscan.TemplateMiddle {
		t.push(closed)
	}

	return kind, codePosition{operand: kind == jsscan.TemplateTail}
}

func (t *codeTracker) closeParenthesis() codePosition {
	if !t.closes(parenthesis) {
		return codePosition{operand: true}
	}

	closed := t.pop()
	if closed.function == expressed {
		t.around().body = true
	}

	return codePosition{
		operand:    !closed.condition,
		statement:  closed.condition,
		parameters: closed.function != noConstruct,
	}
}

func (t *codeTracker) closeSquare() codePosition {
	if t.closes(square) {
		t.pop()
	}

	return codePosition{operand: true}
}

func isName(kind jsscan.Kind) bool {
	switch kind {
	case jsscan.Identifier, jsscan.PrivateName, jsscan.Keyword:
		return true
	case jsscan.EOF,
		jsscan.Number,
		jsscan.String,
		jsscan.Template,
		jsscan.TemplateHead,
		jsscan.TemplateMiddle,
		jsscan.TemplateTail,
		jsscan.RegExp,
		jsscan.Punctuator:
	}

	return false
}
