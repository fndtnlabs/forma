package forma

import (
	"strings"
	"unicode/utf8"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

type headerRule int

const (
	headerNone headerRule = iota
	headerOptional
	headerRequired
)

type tightness int

const (
	tightNever tightness = iota
	tightWithHeader
	tightAlways
)

type tagSyntax struct {
	header  headerRule
	tight   tightness
	grammar func(b *builder, tag *blockTag) bool
}

type headerCursor struct {
	s        *jsscan.Scanner
	source   string
	state    codeState
	kind     jsscan.Kind
	gap      Span
	end      int
	depth    int
	nested   int
	operand  bool
	afterDot bool
}

func svelteBlockSyntax() *blockSyntax {
	return &blockSyntax{
		opens:  opensSvelteBlock,
		breaks: opensSvelteBlock,
		read:   svelteBlockToken,
		kinds:  svelteBlockKinds(),
	}
}

func svelteBlockKinds() []blockKind {
	return []blockKind{
		{
			name: ifBlock,
			branches: []branchKind{
				{name: elseIfBranch},
				{name: elseBranch, last: true},
			},
		},
		{name: eachBlock, branches: []branchKind{{name: elseBranch, last: true}}},
		{name: awaitBlock, branches: []branchKind{
			{name: thenBranch, unique: true},
			{name: catchBranch, unique: true},
		}},
		{name: "key"},
		{name: snippetBlock},
		{name: htmlTag, void: true},
		{name: constTag, void: true},
		{name: "render", void: true},
		{name: "debug", void: true},
	}
}

func opensSvelteBlock(b *builder) bool {
	return svelteSigil(b, b.pos) >= 0
}

func svelteSigil(parser *builder, open int) int {
	if parser.source[open] != '{' {
		return -1
	}

	sigil := parser.afterSpace(open+len("{"), jsscan.IsSpace)

	switch rest := parser.source[sigil:]; {
	case rest == "":
		return -1
	case strings.IndexByte("#:@", rest[0]) >= 0:
		return sigil
	case rest[0] == '/' && !strings.HasPrefix(rest, "//") && !strings.HasPrefix(rest, "/*"):
		return sigil
	default:
		return -1
	}
}

func svelteBlockToken(parser *builder) token {
	start := parser.pos
	sigil := svelteSigil(parser, start)
	tag := &blockTag{role: sigilRole(parser.source[sigil]), void: parser.source[sigil] == '@'}
	readBlockName(parser, tag, sigil+1)

	if tag.void && tag.name == "attach" && parser.expressions.attachments {
		expression := svelteBraces(parser, start)

		return token{Span: expression.Span, kind: tokenExpression, expression: expression}
	}

	code := parser.scanCode(start, tag.nameSpan.End)
	tag.header = parser.header(code.Code, jsscan.IsSpace)

	checkSvelteBlockTag(parser, tag, code, sigil)

	return token{Span: code.Span, kind: tokenBlock, block: tag}
}

func sigilRole(sigil byte) blockRole {
	switch sigil {
	case ':':
		return blockBranch
	case '/':
		return blockEnd
	default:
		return blockOpen
	}
}

func readBlockName(parser *builder, tag *blockTag, start int) {
	end := parser.scanWhile(start, len(parser.source), isAlpha)
	tag.name = parser.source[start:end]
	tag.nameSpan = Span{start, end}

	if tag.role != blockBranch || tag.name != elseBranch {
		return
	}

	next := parser.afterSpace(end, jsscan.IsSpace)

	word := parser.scanWhile(next, len(parser.source), isAlpha)
	if parser.source[next:word] == ifBlock {
		tag.name = elseIfBranch
		tag.nameSpan.End = word
	}
}

func checkSvelteBlockTag(parser *builder, tag *blockTag, code *Expression, sigil int) {
	syntax, known := svelteSyntaxOf(parser, tag)
	if !known {
		return
	}

	if sigil > code.Start+len("{") && syntax.tightFor(tag) {
		parser.report(code.Start, sigil+1, ErrInvalidBlockTag)
	}

	if !validHeader(parser, tag, code, syntax.header) ||
		syntax.grammar != nil && !syntax.grammar(parser, tag) {
		parser.report(code.Start, code.End, ErrInvalidBlockTag)

		return
	}

	if tag.void && tag.name == constTag && !acceptsConst(parser) {
		parser.report(code.Start, code.End, ErrMisplacedBlock)
	}
}

func svelteSyntaxOf(b *builder, tag *blockTag) (tagSyntax, bool) {
	switch tag.role {
	case blockEnd:
		kind := b.kindOf(tag.name)

		return tagSyntax{}, kind != nil && !kind.void
	case blockBranch:
		return svelteBranchSyntax(tag.name)
	case blockOpen:
	}

	return svelteOpeningSyntax(tag)
}

func svelteBranchSyntax(name string) (tagSyntax, bool) {
	switch name {
	case elseBranch:
		return tagSyntax{}, true
	case elseIfBranch:
		return tagSyntax{header: headerRequired, tight: tightAlways}, true
	case thenBranch, catchBranch:
		return tagSyntax{
			header:  headerOptional,
			tight:   tightWithHeader,
			grammar: validBranchPattern,
		}, true
	default:
		return tagSyntax{}, false
	}
}

func svelteOpeningSyntax(tag *blockTag) (tagSyntax, bool) {
	type opening struct {
		void bool
		name string
	}

	syntax := tagSyntax{header: headerRequired, tight: tightAlways}

	switch (opening{tag.void, tag.name}) {
	case opening{false, ifBlock}, opening{false, "key"}, opening{true, htmlTag},
		opening{true, "render"}:
	case opening{false, eachBlock}:
		syntax.grammar = validEach
	case opening{false, awaitBlock}:
		syntax.grammar = validAwait
	case opening{false, snippetBlock}:
		syntax.grammar = snippetSignature
	case opening{true, constTag}:
		syntax.grammar = validConst
	case opening{true, "debug"}:
		syntax.header = headerOptional
	default:
		return tagSyntax{}, false
	}

	return syntax, true
}

func (syntax *tagSyntax) tightFor(tag *blockTag) bool {
	switch syntax.tight {
	case tightAlways:
		return true
	case tightWithHeader:
		return tag.header.Start < tag.header.End
	case tightNever:
	}

	return false
}

func validHeader(b *builder, tag *blockTag, code *Expression, rule headerRule) bool {
	spaced := tag.nameSpan.End < code.Code.End && b.spaceWidth(tag.nameSpan.End, jsscan.IsSpace) > 0

	switch {
	case tag.header.Start < tag.header.End:
		c := cursorAt(b, tag.header.Start, tag.header.End)

		return spaced && rule != headerNone && !c.done()
	case rule == headerRequired:
		return false
	default:
		return !spaced || rule == headerNone || tag.role != blockBranch
	}
}

func validAwait(parser *builder, tag *blockTag) bool {
	for cursor := cursorAt(parser, tag.header.Start, tag.header.End); !cursor.done(); cursor.next() {
		if word := cursor.s.Text(); cursor.topLevel() && cursor.operand &&
			(cursor.kind == jsscan.Identifier && word == thenBranch ||
				cursor.kind == jsscan.Keyword && word == catchBranch) {
			tag.implied = word

			return patternAfter(parser, cursor.s.End(), tag.header.End)
		}
	}

	return true
}

func validBranchPattern(b *builder, tag *blockTag) bool {
	return patternAfter(b, tag.nameSpan.End, tag.header.End)
}

func patternAfter(b *builder, start, end int) bool {
	c := cursorAt(b, start, end)
	if c.done() && c.bare() {
		return true
	}

	return c.spaced() && c.bare() && c.pattern("") && c.done() && c.bare()
}

func validEach(parser *builder, tag *blockTag) bool {
	context, comma := -1, -1

	for cursor := cursorAt(parser, tag.header.Start, tag.header.End); !cursor.done(); cursor.next() {
		switch {
		case !cursor.topLevel():
		case cursor.kind == jsscan.Identifier && cursor.s.Text() == "as":
			context = cursor.s.End()
		case cursor.is(",") && comma < 0:
			comma = cursor.gap.Start
		default:
		}
	}

	if context >= 0 {
		return validContext(parser, context, tag.header.End)
	}

	return comma < 0 || validIndexKey(parser, comma, tag.header.End)
}

func validContext(b *builder, start, end int) bool {
	cursor := cursorAt(b, start, end)
	if !cursor.spaced() || !cursor.bare() || !cursor.pattern(",(") {
		return false
	}

	if cursor.is(",") {
		if _, indexed := cursor.index(); !indexed {
			return false
		}
	}

	if cursor.is("(") && (!cursor.bare() || !cursor.group()) {
		return false
	}

	return cursor.done() && cursor.bare()
}

func validIndexKey(b *builder, comma, end int) bool {
	cursor := cursorAt(b, comma, end)

	index, indexed := cursor.index()
	if !indexed {
		return false
	}

	if cursor.done() {
		return cursor.bare()
	}

	return cursor.bare() && cursor.is("(") && cursor.wraps(index) && cursor.done() && cursor.bare()
}

func validConst(b *builder, tag *blockTag) bool {
	cursor := cursorAt(b, tag.header.Start, tag.header.End)
	if !cursor.bare() || !cursor.pattern("=") || !cursor.bare() || !cursor.is("=") {
		return false
	}

	cursor.next()

	return !cursor.done()
}

func snippetSignature(b *builder, tag *blockTag) bool {
	cursor := cursorAt(b, tag.header.Start, tag.header.End)
	if !cursor.bare() || !cursor.identifier() {
		return false
	}

	cursor.next()

	if cursor.is("<") && cursor.bare() && !cursor.typeParameters() {
		return false
	}

	return cursor.is("(") && cursor.bare() && cursor.parameters() && cursor.done() && cursor.bare()
}

func acceptsConst(b *builder) bool {
	top := b.top()

	switch {
	case top == nil:
		return false
	case top.block != nil:
		return true
	case !top.holdsElement():
		return false
	default:
	}

	switch traits := svelteTraitsOf(top.element.Name); {
	case traits&holdsConst != 0:
		return true
	case traits&regularAttributes == 0 && frameRole(top) != regularRole:
		return false
	default:
		return containsAttribute(top.element.Attributes, slotElement)
	}
}

func cursorAt(b *builder, start, end int) headerCursor {
	cursor := headerCursor{
		s:      b.codeScanner(),
		source: b.source,
		end:    end,
		gap:    Span{start, start},
	}
	cursor.s.Reset(start)
	cursor.next()

	return cursor
}

func (c *headerCursor) next() {
	previous := c.gap.End
	if c.kind != jsscan.EOF {
		previous = c.s.End()
	}

	c.operand, c.afterDot = c.state.operand, c.state.afterDot
	c.kind, _ = c.state.track(c.s, c.s.Scan())
	c.state.advance(c.s, c.kind)
	c.gap = Span{previous, min(c.s.Start(), c.end)}
	c.depth += c.nested
	c.nested = bracketDepth(c.kind, c.s.Text())

	if c.s.Start() >= c.end {
		c.kind = jsscan.EOF
	}
}

func (c *headerCursor) done() bool {
	return c.kind == jsscan.EOF
}

func (c *headerCursor) topLevel() bool {
	return c.depth+c.nested == 0 && len(c.state.templates) == 0 && !c.afterDot
}

func (c *headerCursor) bare() bool {
	return isBlank(c.source[c.gap.Start:c.gap.End])
}

func (c *headerCursor) spaced() bool {
	character, _ := utf8.DecodeRuneInString(c.source[c.gap.Start:c.gap.End])

	return jsscan.IsSpace(character)
}

func (c *headerCursor) is(text string) bool {
	return c.kind == jsscan.Punctuator && c.s.Text() == text
}

func (c *headerCursor) identifier() bool {
	return c.kind == jsscan.Identifier && plainIdentifier(c.s.Text())
}

func (c *headerCursor) pattern(annotationEnds string) bool {
	switch {
	case c.identifier():
		c.next()
	case c.is("{") || c.is("["):
		if !c.group() {
			return false
		}
	default:
		return false
	}

	if c.is(":") && c.bare() {
		c.annotation(annotationEnds)
	}

	return true
}

func (c *headerCursor) group() bool {
	outer := c.depth

	for c.next(); c.depth != outer; c.next() {
		if c.done() {
			return false
		}
	}

	return true
}

func (c *headerCursor) annotation(ends string) {
	outer, angles := c.depth, 0

	for c.next(); !c.done(); c.next() {
		if text := c.s.Text(); c.depth == outer && angles == 0 && c.kind == jsscan.Punctuator &&
			len(text) == 1 && strings.Contains(ends, text) {
			return
		}

		angles += c.angles()
	}
}

func (c *headerCursor) angles() int {
	text := c.s.Text()
	if c.kind != jsscan.Punctuator || text == "=>" {
		return 0
	}

	return strings.Count(text, "<") - strings.Count(text, ">")
}

func (c *headerCursor) index() (string, bool) {
	if !c.is(",") || !c.bare() {
		return "", false
	}

	c.next()

	if !c.bare() || !c.identifier() {
		return "", false
	}

	name := c.s.Text()
	c.next()

	return name, true
}

func (c *headerCursor) wraps(name string) bool {
	opened := 0

	for ; c.is("("); c.next() {
		opened++
	}

	if c.kind != jsscan.Identifier || c.s.Text() != name {
		return false
	}

	for c.next(); opened > 0 && c.is(")"); c.next() {
		opened--
	}

	return opened == 0
}

func (c *headerCursor) typeParameters() bool {
	depth := 0

	for ; !c.done(); c.next() {
		if strings.ContainsAny(c.source[c.gap.Start:c.gap.End], "<>") {
			return false
		}

		if depth += c.angles(); depth <= 0 {
			c.next()

			return depth == 0
		}
	}

	return false
}

func (c *headerCursor) parameters() bool {
	outer := c.depth

	for c.next(); c.depth != outer; c.next() {
		if c.done() || strings.ContainsAny(c.source[c.gap.Start:c.gap.End], "()") ||
			c.kind != jsscan.Punctuator && strings.ContainsAny(c.s.Text(), "()") {
			return false
		}
	}

	return true
}

func bracketDepth(kind jsscan.Kind, text string) int {
	switch {
	case kind != jsscan.Punctuator:
		return 0
	case text == "{" || text == "[" || text == "(":
		return 1
	case text == "}" || text == "]" || text == ")":
		return -1
	default:
		return 0
	}
}

func plainIdentifier(name string) bool {
	switch name {
	case "arguments", awaitBlock, "eval":
		return false
	default:
		return !strings.ContainsRune(name, '\\')
	}
}
