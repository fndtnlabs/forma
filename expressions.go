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

type angle int

const (
	opensTag angle = iota
	opensBound
	opensParameters
)

type fenceTracker struct {
	substitutions []int
	operand       bool
}

type codeState struct {
	expression *Expression
	runs       []Span
	tracker    codeTracker
	tokens     int
	spread     bool
	sole       bool
	inContent  bool
	markupLed  bool
	textAfter  bool

	templateValue bool
}

type markupExpression struct {
	Expression

	runs [2]Span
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

		kind, closed := state.tracker.track(scanner, kind)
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

	var tracker fenceTracker

	for kind := scanner.Scan(); kind != jsscan.EOF; kind = scanner.Scan() {
		if start := scanner.Start(); len(tracker.substitutions) == 0 &&
			strings.HasPrefix(b.source[start:], frontmatterFence) && b.startsLine(start) {
			return start
		}

		b.checkEncoding(scanner, kind)
		tracker.track(scanner, kind)
	}

	return -1
}

func (f *fenceTracker) track(scanner *jsscan.Scanner, kind jsscan.Kind) {
	switch {
	case f.startsRegExp(scanner, kind):
		scanner.RescanRegExp()

		f.operand = true

		return
	case kind == jsscan.TemplateHead:
		f.substitutions = append(f.substitutions, 0)
	case kind == jsscan.Punctuator && len(f.substitutions) > 0:
		f.trackBrace(scanner)
	default:
	}

	f.operand = f.endsOperand(scanner.Text())
}

func (f *fenceTracker) startsRegExp(scanner *jsscan.Scanner, kind jsscan.Kind) bool {
	return kind == jsscan.Punctuator && scanner.Text()[0] == '/' &&
		(!f.operand || scanner.FollowsLineBreak())
}

func (f *fenceTracker) trackBrace(scanner *jsscan.Scanner) {
	innermost := len(f.substitutions) - 1

	switch text := scanner.Text(); {
	case text == "{":
		f.substitutions[innermost]++
	case text != "}":
	case f.substitutions[innermost] > 0:
		f.substitutions[innermost]--
	case scanner.RescanTemplate() == jsscan.TemplateTail:
		f.substitutions = f.substitutions[:innermost]
	default:
	}
}

func (f *fenceTracker) endsOperand(text string) bool {
	last := text[len(text)-1]

	return isAlphanumeric(last) || strings.IndexByte("_$)]'\"`", last) >= 0 ||
		last == '}' && len(f.substitutions) > 0
}

func (b *builder) checkEncoding(s *jsscan.Scanner, kind jsscan.Kind) {
	if kind == jsscan.Punctuator && !utf8.ValidString(s.Text()) {
		b.report(s.Start(), s.End(), ErrInvalidUTF8InCode)
	}
}

func (b *builder) startsLine(offset int) bool {
	before := strings.TrimRight(b.source[:offset], " \t")

	return strings.HasSuffix(before, "\n") || strings.HasSuffix(before, "\r")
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
	b.codeTag = b.rules.jsxNames

	nested, ok := b.nested(start, false, b.run)
	b.codeTag = false

	if !ok {
		scanner.Reset(b.pos)

		return
	}

	if state.tokens == 0 && len(nested) == 1 {
		element, ok := nested[0].(*Element)
		state.sole = ok && element.Start == start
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
	state.tracker.skip(codePosition{
		operand:  true,
		complete: true,
		markup:   !state.tracker.at.prefixed,
	})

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
	if b.dialect.Fragments && b.byteAt(b.codeScanner().TriviaEnd(start+len("<"))) == '>' {
		return true
	}

	if len(nested) == 0 {
		return false
	}

	_, ok := nested[0].(*Element)

	return ok
}

func (c *codeState) count(scanner *jsscan.Scanner, kind jsscan.Kind) {
	if c.tokens == 0 {
		c.spread = isPunctuator(scanner, kind, "...")
	}

	c.tokens++
}

func (c *codeState) endsTemplateValue(kind jsscan.Kind) bool {
	return c.templateValue && c.tracker.braces == 0 &&
		(kind == jsscan.Template || kind == jsscan.TemplateTail)
}

func (c *codeState) settle() *Expression {
	expression := c.expression
	expression.Empty = c.tokens == 0
	expression.Spread = c.spread
	expression.SoleElement = c.tokens == 1 && c.sole

	return expression
}

func (b *builder) readAngle(scanner *jsscan.Scanner, state *codeState) bool {
	if !b.expressions.javaScript {
		return false
	}

	position := state.tracker.at
	compares := position.operand || position.typed || state.tracker.afterDot()

	switch {
	case position.markup || !compares && !b.skipTypeParameters(scanner, state):
		b.nest(scanner, state)

		return true
	case compares && !b.skipTypeArguments(scanner, state):
		return false
	default:
	}

	state.tokens++
	state.tracker.skip(codePosition{operand: true, typed: position.typed})

	return true
}

func (b *builder) skipTypeArguments(scanner *jsscan.Scanner, state *codeState) bool {
	position := state.tracker.at
	if position.complete || position.operand && position.typed && scanner.FollowsLineBreak() {
		return false
	}

	start := scanner.Start()
	declares := state.tracker.declaresTypes()

	end, ok := b.typeListEnd(scanner, declares || state.tracker.previous == asyncWord)
	if ok && (declares || position.typed || b.followsTypeArguments(scanner, end)) {
		scanner.Reset(end)

		return true
	}

	scanner.Reset(start)
	scanner.Scan()

	return false
}

func (b *builder) skipTypeParameters(scanner *jsscan.Scanner, state *codeState) bool {
	if state.inContent && state.tokens == 0 {
		return false
	}

	start := scanner.Start()

	if opened := openedAt(scanner); opened != opensTag {
		scanner.Reset(start + len("<"))

		end, ok := b.typeListEnd(scanner, true)
		if ok && (opened == opensParameters || b.byteAt(scanner.TriviaEnd(end)) == '(') {
			scanner.Reset(end)

			return true
		}
	}

	scanner.Reset(start)
	scanner.Scan()

	return false
}

func openedAt(scanner *jsscan.Scanner) angle {
	kind := scanner.Scan()
	if kind == jsscan.Keyword && scanner.Text() == "const" {
		kind = scanner.Scan()
	}

	if kind != jsscan.Identifier {
		return opensTag
	}

	scanner.Scan()

	switch scanner.Text() {
	case ",", "=":
		return opensParameters
	case "extends":
		return boundAt(scanner)
	default:
		return opensTag
	}
}

func boundAt(scanner *jsscan.Scanner) angle {
	scanner.Scan()

	switch scanner.Text() {
	case "", "=", ">", "/":
		return opensTag
	default:
		return opensBound
	}
}

func (b *builder) skipTagTypeArguments() {
	if b.peek(0) != '<' {
		return
	}

	s := b.codeScanner()
	s.Reset(b.pos)
	s.Scan()

	end, ok := b.typeListEnd(s, false)
	if !ok {
		return
	}

	if strings.TrimSpace(b.source[b.pos+len("<"):end-len(">")]) == "" {
		b.report(b.pos, end, ErrEmptyTypeArguments)
	}

	b.pos = end
}
