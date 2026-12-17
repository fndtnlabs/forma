package forma

import (
	"strings"
	"unicode/utf8"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

type expressionSyntax struct {
	interpolation Interpolation
	opens         func(b *builder) bool
	read          func(b *builder, content readMode) *Expression
	attribute     func(b *builder, written *Attribute) bool
	value         func(b *builder, written *Attribute) bool
	settle        func(b *builder)
	quotedValues  bool
	attachments   bool
	javaScript    bool
}

func expressionsOf(expressions Expressions) expressionSyntax {
	switch syntax := expressions.(type) {
	case Interpolation:
		return interpolationSyntax(&syntax)
	case *Interpolation:
		if syntax != nil {
			return interpolationSyntax(syntax)
		}
	case JavaScript, *JavaScript:
		return expressionSyntax{
			opens:      opensBrace,
			read:       readBraces,
			attribute:  expressionAttribute,
			javaScript: true,
		}
	case *expressionSyntax:
		if syntax != nil {
			return *syntax
		}
	default:
	}

	return expressionSyntax{}
}

func interpolationSyntax(syntax *Interpolation) expressionSyntax {
	if syntax.Open == "" || syntax.Close == "" {
		return expressionSyntax{}
	}

	result := expressionSyntax{
		interpolation: *syntax,
		opens:         opensInterpolation,
		read:          (*builder).readInterpolation,
		quotedValues:  syntax.Attributes,
	}

	if syntax.Decoded {
		result.settle = (*builder).settleInterpolations
	}

	return result
}

func opensBrace(b *builder) bool {
	return b.peek(0) == '{'
}

func readBraces(b *builder, _ readMode) *Expression {
	return b.braces(b.pos)
}

func expressionAttribute(b *builder, written *Attribute) bool {
	*written = attributeOf(b.braces(b.pos))

	return true
}

func attributeOf(expression *Expression) Attribute {
	return Attribute{
		Span:       expression.Span,
		NameSpan:   Span{expression.Start, expression.Start},
		HasValue:   true,
		ValueSpan:  expression.Span,
		Expression: expression,
	}
}

type codeState struct {
	expression *Expression
	runs       []Span
	tokens     int
	spread     bool
	sole       bool
	templates  []bool
	controls   []int
	parens     int
	afterDot   bool
	operand    bool
	control    bool
	inContent  bool
	markupLed  bool
	textAfter  bool

	templateValue bool
}

type markupExpression struct {
	Expression

	runs [2]Span
}

func (state *codeState) advance(s *jsscan.Scanner, kind jsscan.Kind) {
	text := s.Text()
	closesCondition := state.trackParentheses(kind, text)
	state.operand = state.endsOperand(kind, text) && !closesCondition
	state.control = kind == jsscan.Keyword && !state.afterDot && takesCondition(text) ||
		state.control && text == "await"
	state.afterDot = kind == jsscan.Punctuator && (text == "." || text == "?.")
}

func (state *codeState) track(s *jsscan.Scanner, kind jsscan.Kind) (jsscan.Kind, bool) {
	switch kind {
	case jsscan.TemplateHead:
		state.templates = append(state.templates, true)
	case jsscan.Punctuator:
		return state.trackPunctuator(s)
	case jsscan.EOF,
		jsscan.Identifier,
		jsscan.PrivateName,
		jsscan.Keyword,
		jsscan.Number,
		jsscan.String,
		jsscan.Template,
		jsscan.TemplateMiddle,
		jsscan.TemplateTail,
		jsscan.RegExp:
	}

	return kind, false
}

func (state *codeState) endsOperand(kind jsscan.Kind, text string) bool {
	if state.afterDot {
		return isName(kind)
	}

	switch kind {
	case jsscan.Identifier:
		return !takesOperand(text)
	case jsscan.Keyword:
		return isLiteralKeyword(text)
	case jsscan.PrivateName, jsscan.Number, jsscan.String, jsscan.Template, jsscan.TemplateTail,
		jsscan.RegExp:
		return true
	case jsscan.Punctuator:
		return state.punctuatorEndsOperand(text)
	case jsscan.EOF, jsscan.TemplateHead, jsscan.TemplateMiddle:
	}

	return false
}

func (state *codeState) punctuatorEndsOperand(text string) bool {
	switch text {
	case "!":
		return state.operand
	case ")", "]", "++", "--":
		return true
	default:
		return false
	}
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

func isLiteralKeyword(word string) bool {
	switch word {
	case "this", "true", "false", "null":
		return true
	default:
		return false
	}
}

func takesOperand(word string) bool {
	switch word {
	case "as", "asserts", "await", "infer", "is", "keyof", "of", "satisfies":
		return true
	default:
		return false
	}
}

func isPunctuator(s *jsscan.Scanner, kind jsscan.Kind, text string) bool {
	return kind == jsscan.Punctuator && s.Text() == text
}

func (b *builder) braces(start int) *Expression {
	return b.scanCode(start, start+len("{"))
}

func (b *builder) codeScanner() *jsscan.Scanner {
	if b.scanner == nil {
		b.scanner = jsscan.New(b.source)
	}

	return b.scanner
}

func (b *builder) scanCode(start, from int) *Expression {
	state := b.newCodeState(Span{start, len(b.source)}, Span{from, len(b.source)})

	return b.readCode(&state)
}

func (b *builder) templateValue(start int) *Expression {
	state := b.newCodeState(Span{start, len(b.source)}, Span{start, len(b.source)})
	state.templateValue = true

	return b.readCode(&state)
}

func (b *builder) readCode(state *codeState) *Expression {
	start := state.expression.Start
	scanner := b.codeScanner()
	scanner.Reset(state.expression.Code.Start)

	for {
		kind := scanner.Scan()
		if kind == jsscan.EOF {
			b.report(start, len(b.source), ErrEOFInExpression)
			b.pos = len(b.source)

			return state.settle()
		}

		b.checkEncoding(scanner, kind)

		if isPunctuator(scanner, kind, "<") && b.readAngle(scanner, state) {
			continue
		}

		kind, closed := state.track(scanner, kind)
		if closed {
			return b.closeCode(scanner, state, scanner.Start())
		}

		state.count(scanner, kind)

		if state.endsTemplateValue(kind) {
			return b.closeCode(scanner, state, scanner.End())
		}
	}
}

func (b *builder) newCodeState(span, code Span) codeState {
	if !b.expressions.javaScript {
		return codeState{expression: &Expression{Span: span, Code: code}}
	}

	holder := &markupExpression{Expression: Expression{Span: span, Code: code}}

	return codeState{expression: &holder.Expression, runs: holder.runs[:0], inContent: !b.inTag}
}

func (b *builder) codeValue(opener byte) *Expression {
	if opener == '{' {
		return b.braces(b.pos)
	}

	return b.templateValue(b.pos)
}

func (b *builder) fenceAfter(from int) int {
	scanner := b.codeScanner()
	scanner.Reset(from)

	var state codeState

	for kind := scanner.Scan(); kind != jsscan.EOF; kind = scanner.Scan() {
		if start := scanner.Start(); b.startsLine(start) &&
			strings.HasPrefix(b.source[start:], frontmatterFence) {
			return start
		}

		b.checkEncoding(scanner, kind)

		kind, _ = state.track(scanner, kind)
		state.advance(scanner, kind)
	}

	return -1
}

func (b *builder) checkEncoding(s *jsscan.Scanner, kind jsscan.Kind) {
	if kind == jsscan.Punctuator && !utf8.ValidString(s.Text()) {
		b.report(s.Start(), s.End(), ErrInvalidUTF8InCode)
	}
}

func (b *builder) startsLine(offset int) bool {
	return offset > 0 && (b.source[offset-1] == '\n' || b.source[offset-1] == '\r')
}

func (b *builder) closeCode(s *jsscan.Scanner, state *codeState, codeEnd int) *Expression {
	if state.textAfter {
		b.report(state.expression.Start, len(b.source), ErrEOFInExpression)
	}

	b.pos = s.End()
	state.expression.End = b.pos
	state.expression.Code.End = codeEnd

	return state.settle()
}

func (b *builder) nest(scanner *jsscan.Scanner, state *codeState) {
	start := scanner.Start()
	b.pos = start
	b.codeTag = b.rules.codeTagSpace

	nested, ok := b.nested(start, false, b.run)
	b.codeTag = false

	if !ok {
		scanner.Reset(b.pos)

		return
	}

	if state.tokens == 0 && len(nested) == 1 {
		_, state.sole = nested[0].(*Element)
	}

	state.markupLed = state.markupLed || state.tokens == 0 && state.inContent
	state.textAfter = state.markupLed && b.textAfter(nested)

	if b.buildsMarkup(start, nested) {
		if state.expression.Markup == nil {
			state.expression.Markup = state.runs
		}

		state.expression.Markup = append(state.expression.Markup, Span{start, b.pos})
	}

	state.expression.Children = append(state.expression.Children, nested...)
	state.tokens++
	state.afterDot = false
	state.operand = false

	scanner.Reset(b.pos)
}

func (b *builder) textAfter(nested []Node) bool {
	if b.rules.readsTextAfter == nil || len(nested) == 0 {
		return false
	}

	element, ok := nested[len(nested)-1].(*Element)

	return ok && element.EndTag != nil && element.End == b.pos && b.rules.readsTextAfter(element)
}

func (b *builder) buildsMarkup(start int, nested []Node) bool {
	if b.dialect.Fragments &&
		strings.HasPrefix(strings.TrimLeft(b.source[start+len("<"):], spaceCharacters), ">") {
		return true
	}

	if len(nested) == 0 {
		return false
	}

	_, ok := nested[0].(*Element)

	return ok
}

func (state *codeState) count(scanner *jsscan.Scanner, kind jsscan.Kind) {
	if state.tokens == 0 {
		state.spread = isPunctuator(scanner, kind, "...")
	}

	state.tokens++
	state.advance(scanner, kind)
}

func (state *codeState) endsTemplateValue(kind jsscan.Kind) bool {
	return state.templateValue && len(state.templates) == 0 &&
		(kind == jsscan.Template || kind == jsscan.TemplateTail)
}

func (state *codeState) trackParentheses(kind jsscan.Kind, text string) bool {
	if kind != jsscan.Punctuator {
		return false
	}

	switch text {
	case "(":
		state.parens++
		if state.control {
			state.controls = append(state.controls, state.parens)
		}
	case ")":
		last := len(state.controls) - 1

		closes := last >= 0 && state.controls[last] == state.parens
		if closes {
			state.controls = state.controls[:last]
		}

		state.parens--

		return closes
	default:
	}

	return false
}

func takesCondition(word string) bool {
	switch word {
	case "if", "while", "for", "with":
		return true
	default:
		return false
	}
}

func (state *codeState) trackPunctuator(scanner *jsscan.Scanner) (jsscan.Kind, bool) {
	switch text := scanner.Text(); {
	case (text == "/" || text == "/=") && !state.operand:
		return scanner.RescanRegExp(), false
	case text == "{":
		state.templates = append(state.templates, false)
	case text == "}" && len(state.templates) == 0:
		return jsscan.Punctuator, true
	case text == "}":
		return state.closeBrace(scanner), false
	default:
	}

	return jsscan.Punctuator, false
}

func (state *codeState) closeBrace(scanner *jsscan.Scanner) jsscan.Kind {
	inTemplate := state.templates[len(state.templates)-1]
	state.templates = state.templates[:len(state.templates)-1]

	if !inTemplate {
		return jsscan.Punctuator
	}

	kind := scanner.RescanTemplate()
	if kind == jsscan.TemplateMiddle {
		state.templates = append(state.templates, true)
	}

	return kind
}

func (state *codeState) settle() *Expression {
	expression := state.expression
	expression.Empty = state.tokens == 0
	expression.Spread = state.spread
	expression.SoleElement = state.tokens == 1 && state.sole

	return expression
}

func (b *builder) readAngle(scanner *jsscan.Scanner, state *codeState) bool {
	if !state.operand {
		if b.expressions.javaScript {
			b.nest(scanner, state)
		}

		return b.expressions.javaScript
	}

	if !b.expressions.javaScript || !b.skipTypeArguments(scanner) {
		return false
	}

	state.tokens++
	state.afterDot = false

	return true
}

func (b *builder) skipTypeArguments(scanner *jsscan.Scanner) bool {
	start := scanner.Start()

	end, ok := typeArgumentsEnd(scanner)
	if ok && b.followsTypeArguments(scanner, end) {
		scanner.Reset(end)

		return true
	}

	scanner.Reset(start)
	scanner.Scan()

	return false
}

func (b *builder) skipTagTypeArguments() {
	from := b.pos
	b.skipTagSpace()

	if b.peek(0) != '<' {
		b.pos = from

		return
	}

	s := b.codeScanner()
	s.Reset(b.pos)
	s.Scan()

	end, ok := typeArgumentsEnd(s)
	if !ok {
		b.pos = from

		return
	}

	if strings.TrimSpace(b.source[b.pos+len("<"):end-len(">")]) == "" {
		b.report(b.pos, end, ErrEmptyTypeArguments)
	}

	b.pos = end
}

type typeFrame struct {
	opener    string
	extends   int
	questions int
}

type typeArguments struct {
	shallow  [8]typeFrame
	deeper   []typeFrame
	depth    int
	unread   int
	optional bool
}

type typeStep int

const (
	typeContinues typeStep = iota
	typeClosed
	typeInvalid
)

func typeArgumentsEnd(scanner *jsscan.Scanner) (int, bool) {
	var list typeArguments

	list.push("<")

	for {
		switch list.token(scanner.Scan(), scanner.Text()) {
		case typeInvalid:
			return 0, false
		case typeClosed:
			return scanner.End() - list.unread, true
		case typeContinues:
		}
	}
}

func (list *typeArguments) token(kind jsscan.Kind, text string) typeStep {
	if list.optional && !followsOptional(list.top().opener, text) {
		return typeInvalid
	}

	list.optional = false

	switch kind {
	case jsscan.Keyword:
		if text == "extends" {
			list.top().extends++
		}
	case jsscan.Identifier, jsscan.Number, jsscan.String, jsscan.Template:
	case jsscan.Punctuator:
		return list.read(text)
	case jsscan.EOF,
		jsscan.PrivateName,
		jsscan.TemplateHead,
		jsscan.TemplateMiddle,
		jsscan.TemplateTail,
		jsscan.RegExp:
		return typeInvalid
	}

	return typeContinues
}

func (list *typeArguments) top() *typeFrame {
	if list.depth > len(list.shallow) {
		return &list.deeper[list.depth-len(list.shallow)-1]
	}

	return &list.shallow[list.depth-1]
}

func (list *typeArguments) push(opener string) {
	list.depth++
	if list.depth <= len(list.shallow) {
		list.shallow[list.depth-1] = typeFrame{opener: opener}

		return
	}

	list.deeper = append(list.deeper[:list.depth-len(list.shallow)-1], typeFrame{opener: opener})
}

func (list *typeArguments) pop() {
	list.depth--
}

func (list *typeArguments) read(text string) typeStep {
	switch text {
	case "<", "(", "[", "{":
		list.push(text)
	case ")", "]", "}":
		return list.closeBracket(text)
	case "?":
		return list.question()
	case ":":
		return list.colon()
	default:
		if strings.Trim(text, ">") == "" {
			return list.closeAngles(len(text))
		}

		if !inType(text, list.top().opener) {
			return typeInvalid
		}
	}

	return typeContinues
}

func (list *typeArguments) question() typeStep {
	top := list.top()

	switch {
	case top.extends > 0:
		top.extends--
		top.questions++
	case top.opener != "<":
		list.optional = true
	default:
		return typeInvalid
	}

	return typeContinues
}

func (list *typeArguments) colon() typeStep {
	top := list.top()

	switch {
	case top.questions > 0:
		top.questions--
	case top.opener == "<":
		return typeInvalid
	default:
	}

	return typeContinues
}

func (list *typeArguments) closeAngles(count int) typeStep {
	for closed := range count {
		if list.top().opener != "<" {
			return typeInvalid
		}

		list.pop()

		if list.depth == 0 {
			list.unread = count - closed - 1

			return typeClosed
		}
	}

	return typeContinues
}

func (list *typeArguments) closeBracket(text string) typeStep {
	if list.top().opener != openingBracket(text) {
		return typeInvalid
	}

	list.pop()

	return typeContinues
}

func openingBracket(closing string) string {
	switch closing {
	case ")":
		return "("
	case "]":
		return "["
	default:
		return "{"
	}
}

func followsOptional(opener, text string) bool {
	switch opener {
	case "{":
		return text == ":" || text == "("
	case "(":
		return text == ":" || text == "," || text == ")"
	default:
		return text == ":" || text == "," || text == "]"
	}
}

func inType(punctuator, opener string) bool {
	switch punctuator {
	case ",", ".", "|", "&", "=>", "...", "-", "+":
		return true
	case ";":
		return opener == "{"
	default:
		return false
	}
}

func (b *builder) followsTypeArguments(scanner *jsscan.Scanner, end int) bool {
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
		case "??", "||", "&&", "|", "^", "&", "==", "!=", "===", "!==", "<=", ">=", "<<", ">>",
			">>>", "*", "/", "%", "**":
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
		case "(", "[", "{", "/", "/=", "~", "!", "++", "--", "@":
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
