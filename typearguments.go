package forma

import (
	"strings"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	rereadTypeTokens = 64
	rereadGap        = 256
)

type typeState int

const (
	typeStarts typeState = iota
	typeComplete
	typeOptional
	typeNegated
)

type typeFrame struct {
	opener    byte
	reopens   bool
	extends   int
	questions int
	trail     int
}

type typePosition struct {
	offset    int
	extends   int
	questions int
	opener    byte
	state     typeState
	defaults  bool
}

type typeEnd struct {
	offset int
	unread int
	closed bool
}

type typeArguments struct {
	shallow  [8]typeFrame
	deeper   []typeFrame
	depth    int
	tokens   int
	end      typeEnd
	state    typeState
	defaults bool
	trail    []typePosition
	ends     map[typePosition]typeEnd
}

type typeStep int

const (
	typeContinues typeStep = iota
	typeClosed
	typeInvalid
)

func (b *builder) typeListEnd(scanner *jsscan.Scanner, defaults bool) (int, bool) {
	list := typeArguments{ends: b.typeEnds, defaults: defaults}
	list.push('<')

	for {
		if list.tokens == rereadTypeTokens && list.ends == nil {
			b.typeEnds = map[typePosition]typeEnd{}
			list.ends = b.typeEnds
		}

		switch list.next(scanner) {
		case typeInvalid:
			list.settle(0, typeEnd{})

			return 0, false
		case typeClosed:
			return list.end.offset - list.end.unread, true
		case typeContinues:
		}
	}
}

func (a *typeArguments) next(scanner *jsscan.Scanner) typeStep {
	kind := scanner.Scan()
	top := a.top()
	position := typePosition{
		offset:    scanner.Start(),
		extends:   top.extends,
		questions: top.questions,
		opener:    top.opener,
		state:     a.state,
		defaults:  a.readsDefaults(),
	}

	if end, known := a.ends[position]; known {
		scanner.Reset(end.offset)

		return a.closeKnown(end)
	}

	if a.tokens >= rereadTypeTokens {
		a.trail = append(a.trail, position)
	}

	if kind == jsscan.Punctuator && scanner.Text() == "}" && top.opener == substitution {
		kind = scanner.RescanTemplate()
	}

	a.tokens++
	a.end.offset = scanner.End()

	return a.token(kind, scanner.Text())
}

func (a *typeArguments) closeKnown(end typeEnd) typeStep {
	if !end.closed {
		return typeInvalid
	}

	a.end.offset = end.offset

	if a.pop(end.unread) {
		return typeClosed
	}

	return a.closeAngles(end.unread)
}

func (a *typeArguments) settle(from int, end typeEnd) {
	for _, position := range a.trail[from:] {
		a.ends[position] = end
	}

	a.trail = a.trail[:from]
}

func (a *typeArguments) token(kind jsscan.Kind, text string) typeStep {
	if !a.follows(kind, text) {
		return typeInvalid
	}

	switch kind {
	case jsscan.Keyword:
		a.keyword(text)
	case jsscan.TemplateHead:
		a.push(substitution)
	case jsscan.TemplateMiddle:
		a.state = typeStarts
	case jsscan.TemplateTail:
		a.pop(0)
	case jsscan.Identifier, jsscan.Number, jsscan.String, jsscan.Template:
		a.state = stateAfter(text)
	case jsscan.Punctuator:
		return a.read(text)
	case jsscan.EOF,
		jsscan.PrivateName,
		jsscan.RegExp:
		return typeInvalid
	}

	return typeContinues
}

func (a *typeArguments) keyword(text string) {
	a.state = typeStarts

	switch text {
	case "extends":
		a.top().extends++
	case "this", "null", "true", "false":
		a.state = typeComplete
	default:
	}
}

func stateAfter(word string) typeState {
	switch word {
	case "keyof", "infer", "is", "asserts", "readonly", "unique":
		return typeStarts
	default:
		return typeComplete
	}
}

func (a *typeArguments) follows(kind jsscan.Kind, text string) bool {
	opener := a.top().opener

	switch a.state {
	case typeOptional:
		return followsOptional(opener, text)
	case typeNegated:
		return kind == jsscan.Number
	case typeComplete:
		return opener == '{' ||
			text != "(" && text != "-" &&
				kind != jsscan.Template && kind != jsscan.TemplateHead
	case typeStarts:
	}

	return true
}

func (a *typeArguments) top() *typeFrame {
	if a.depth > len(a.shallow) {
		return &a.deeper[a.depth-len(a.shallow)-1]
	}

	return &a.shallow[a.depth-1]
}

func (a *typeArguments) push(opener byte) {
	a.depth++
	opened := typeFrame{opener: opener, reopens: a.state == typeStarts, trail: len(a.trail)}
	a.state = typeStarts

	if a.depth <= len(a.shallow) {
		a.shallow[a.depth-1] = opened

		return
	}

	a.deeper = append(a.deeper[:a.depth-len(a.shallow)-1], opened)
}

func (a *typeArguments) pop(unread int) bool {
	a.end = typeEnd{offset: a.end.offset, unread: unread, closed: true}
	a.settle(a.top().trail, a.end)

	a.state = typeComplete
	if a.top().opener == '<' && a.top().reopens {
		a.state = typeStarts
	}

	a.depth--

	return a.depth == 0
}

func (a *typeArguments) read(text string) typeStep {
	switch text {
	case "<", "(", "[", "{":
		a.push(text[0])
	case ")", "]", "}":
		return a.closeBracket(text)
	case "?":
		return a.question()
	case ":":
		return a.colon()
	case "+", "-":
		return a.sign(text)
	default:
		if strings.Trim(text, ">") == "" {
			return a.closeAngles(len(text))
		}

		return a.separator(text)
	}

	return typeContinues
}

func (a *typeArguments) separator(text string) typeStep {
	if !inType(text, a.top().opener) && (text != "=" || !a.readsDefaults()) {
		return typeInvalid
	}

	a.state = typeStarts

	return typeContinues
}

func (a *typeArguments) readsDefaults() bool {
	return a.defaults && a.depth == 1
}

func (a *typeArguments) question() typeStep {
	top := a.top()
	a.state = typeStarts

	switch {
	case top.extends > 0:
		top.extends--
		top.questions++
	case top.opener != '<':
		a.state = typeOptional
	default:
		return typeInvalid
	}

	return typeContinues
}

func (a *typeArguments) sign(text string) typeStep {
	a.state = typeStarts

	if a.top().opener == '{' {
		return typeContinues
	}

	if text == "+" {
		return typeInvalid
	}

	a.state = typeNegated

	return typeContinues
}

func (a *typeArguments) colon() typeStep {
	top := a.top()
	a.state = typeStarts

	switch {
	case top.questions > 0:
		top.questions--
	case top.opener == '<':
		return typeInvalid
	default:
	}

	return typeContinues
}

func (a *typeArguments) closeAngles(count int) typeStep {
	for closed := range count {
		if a.top().opener != '<' {
			return typeInvalid
		}

		if a.pop(count - closed - 1) {
			return typeClosed
		}
	}

	return typeContinues
}

func (a *typeArguments) closeBracket(text string) typeStep {
	if a.top().opener != openingBracket(text) {
		return typeInvalid
	}

	a.pop(0)

	return typeContinues
}

func openingBracket(closing string) byte {
	switch closing {
	case ")":
		return '('
	case "]":
		return '['
	default:
		return '{'
	}
}

func followsOptional(opener byte, text string) bool {
	switch opener {
	case '{':
		return text == ":" || text == "("
	case '(':
		return text == ":" || text == "," || text == ")"
	default:
		return text == ":" || text == "," || text == "]"
	}
}

func inType(punctuator string, opener byte) bool {
	switch punctuator {
	case ",", ".", "|", "&", "=>", "...":
		return true
	case ";":
		return opener == '{'
	default:
		return false
	}
}

func (b *builder) followsTypeArguments(scanner *jsscan.Scanner, end int) bool {
	if follows, known := b.typeFollowers[end]; known {
		return follows
	}

	follows := b.nextFollowsTypeArguments(scanner, end)
	if scanner.Start()-end < rereadGap {
		return follows
	}

	if b.typeFollowers == nil {
		b.typeFollowers = map[int]bool{}
	}

	b.typeFollowers[end] = follows

	return follows
}

func (b *builder) nextFollowsTypeArguments(scanner *jsscan.Scanner, end int) bool {
	kind := scanner.Scan()
	text := scanner.Text()

	switch {
	case kind == jsscan.Template || kind == jsscan.TemplateHead || text == "(":
		return true
	case kind == jsscan.Punctuator && excludesTypeArguments(text):
		return false
	default:
		return strings.ContainsAny(b.source[end:scanner.Start()], "\n\r\u2028\u2029") ||
			isBinaryOperator(kind, text) || !startsExpression(kind, text)
	}
}

func excludesTypeArguments(punctuator string) bool {
	return punctuator == "+" || punctuator == "-" || punctuator == "<" || punctuator[0] == '>'
}

func isBinaryOperator(kind jsscan.Kind, text string) bool {
	switch kind {
	case jsscan.Keyword, jsscan.Identifier:
		return text == "in" || text == "instanceof" || text == "as" || text == "satisfies"
	case jsscan.Punctuator:
		switch text {
		case "??", "||", "&&", "|", "^", "&", "==", "!=", "===", "!==", "<=", "<<", "*", "/", "%",
			"**":
			return true
		default:
			return false
		}
	case jsscan.EOF,
		jsscan.PrivateName,
		jsscan.Number,
		jsscan.String,
		jsscan.Template,
		jsscan.TemplateHead,
		jsscan.TemplateMiddle,
		jsscan.TemplateTail,
		jsscan.RegExp:
	}

	return false
}

func startsExpression(kind jsscan.Kind, text string) bool {
	switch kind {
	case jsscan.EOF:
		return false
	case jsscan.Punctuator:
		switch text {
		case "[", "{", "/", "/=", "~", "!", "++", "--", "@":
			return true
		default:
			return false
		}
	case jsscan.Identifier,
		jsscan.PrivateName,
		jsscan.Keyword,
		jsscan.Number,
		jsscan.String,
		jsscan.Template,
		jsscan.TemplateHead,
		jsscan.TemplateMiddle,
		jsscan.TemplateTail,
		jsscan.RegExp:
	}

	return true
}
