package forma

import (
	"slices"
	"strings"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	frontmatterFence = "---"
	maxNesting       = 512
)

type builder struct {
	source        string
	dialect       *Dialect
	expressions   expressionSyntax
	blocks        *blockSyntax
	rules         presetRules
	scanner       *jsscan.Scanner
	pos           int
	errors        []Error
	stack         frameStack
	current       *frame
	parent        *Element
	unscoped      scopes
	roots         []Node
	nesting       int
	merged        *Text
	mergedText    strings.Builder
	started       bool
	headClosed    bool
	headable      bool
	bodyStarted   bool
	scriptComment bool
	inTag         bool
	isolated      bool
	plainTag      bool
	documentEnd   bool
	framesetEnd   bool
	doctypeSeen   bool
	seen          map[string]bool

	verbatimElements map[*Element]bool
	nestedVerbatim   bool
	codeTag          bool
	rawEnd           int
	typeEnds         map[typePosition]typeEnd
	typeFollowers    map[int]bool
}

func newBuilder(source string, dialect *Dialect) *builder {
	parser := &builder{
		source:      source,
		dialect:     dialect,
		headable:    true,
		expressions: expressionsOf(dialect.Expressions),
		rules:       dialect.rules,
	}

	if parser.rules.blocks != nil {
		parser.blocks = parser.rules.blocks()
	}

	return parser
}

func (b *builder) add(next *token) {
	if b.blocks != nil && b.awaitBranch(next) {
		return
	}

	switch next.kind {
	case tokenText:
		b.addText(next)
	case tokenStart:
		b.startTag(next)
	case tokenEnd:
		b.endTagToken(next)
	case tokenExpression:
		b.addExpression(next.expression)
	case tokenDoctype:
		b.addDoctype(next)
	case tokenBlock:
		b.addBlock(next)
	case tokenEOF, tokenComment:
		b.checkMarkupInText(next.Span)
		b.appendChild(&Comment{Span: next.Span})
	}
}

func (b *builder) nested(at int, isolated bool, read func()) ([]Node, bool) {
	if b.nesting >= maxNesting {
		b.report(at, len(b.source), ErrNestingTooDeep)
		b.pos = len(b.source)

		return nil, false
	}

	stack, roots, parent, current := b.stack, b.roots, b.parent, b.current
	inTag, wasIsolated, wasVerbatim := b.inTag, b.isolated, b.nestedVerbatim
	b.nestedVerbatim = b.inVerbatim()

	switch {
	case inTag:
		b.parent, b.current = nil, nil
	case isolated:
		b.current = nil
	default:
	}

	b.stack, b.roots, b.inTag, b.isolated = frameStack{}, nil, false, wasIsolated || isolated
	b.nesting++

	read()

	nested := b.roots
	b.stack, b.roots, b.parent, b.current = stack, roots, parent, current
	b.inTag, b.isolated, b.nestedVerbatim = inTag, wasIsolated, wasVerbatim
	b.nesting--

	return nested, true
}

func (b *builder) mode() readMode {
	if top := b.stack.top(); top != nil {
		return top.content
	}

	return b.normalMode(b.nestedVerbatim)
}

func (b *builder) atRoot() bool {
	return b.stack.empty() && b.nesting == 0
}

func (b *builder) appendChild(node Node) {
	if children := b.children(); children != nil {
		*children = append(*children, node)
	}
}

func (b *builder) checkContent(at Span) {
	b.started = true

	if b.dialect.BrowserRepairs && b.documentEnd && b.nesting == 0 && b.atDocumentLevel() {
		b.report(at.Start, at.End, ErrTextAfterDocument)
	}
}

func (b *builder) push(opened *frame) {
	if b.rules.surround != nil {
		opened.surroundings = b.rules.surround(b, opened)
	}

	b.stack.push(opened)
}

func (b *builder) pop(end int, endTag *Span) {
	top := b.stack.pop()

	switch {
	case top.block != nil:
		closeBlock(top.block, end, endTag)

		return
	case top.fragment:
		return
	default:
	}

	element := top.element
	element.End = end
	element.EndTag = endTag
	b.parent = element.Parent

	if !top.closed {
		b.current = top.opener
	}

	if top.is(headElement) {
		b.headClosed = true
	}

	if b.rules.closed != nil {
		b.rules.closed(b, element)
	}
}

func (b *builder) popAbove(index, end int) {
	for index < len(b.stack.frames)-1 {
		b.pop(end, nil)
	}
}

func (b *builder) finish() {
	for top := b.stack.top(); top != nil; top = b.stack.top() {
		if b.settlePendingBlock() {
			continue
		}

		if !top.closed {
			opening := top.opening()
			b.report(opening.Start, opening.End, ErrMissingEndTag)
		}

		b.pop(len(b.source), nil)
	}
}

func (b *builder) skipByteOrderMark() {
	if strings.HasPrefix(b.source, byteOrderMark) {
		b.pos = len(byteOrderMark)
	}
}

func (b *builder) frontmatter() {
	if !b.dialect.Frontmatter {
		return
	}

	rest := b.source[b.pos:]
	open := b.pos + len(rest) - len(strings.TrimLeft(rest, spaceCharacters+byteOrderMark))

	if !strings.HasPrefix(b.source[open:], frontmatterFence) {
		return
	}

	if open > b.pos {
		b.roots = append(b.roots, &Text{Span: Span{b.pos, open}, Text: b.source[b.pos:open]})
	}

	code := open + len(frontmatterFence)

	end := b.fenceAfter(code)
	if end < 0 {
		b.report(open, code, ErrEOFInFrontmatter)
		b.pos = len(b.source)
		b.roots = append(b.roots, &Frontmatter{Span: Span{open, b.pos}, Code: Span{code, b.pos}})

		return
	}

	b.pos = end + len(frontmatterFence)
	b.roots = append(b.roots, &Frontmatter{Span: Span{open, b.pos}, Code: Span{code, end}})
}

func (b *builder) run() {
	for {
		next := b.next(b.mode())
		if next.kind == tokenEOF {
			b.finish()

			return
		}

		b.add(&next)

		if b.nesting > 0 && b.stack.empty() {
			return
		}
	}
}

func (b *builder) inVerbatim() bool {
	top := b.stack.top()
	if top == nil {
		return b.nestedVerbatim
	}

	return top.verbatim
}

func (b *builder) inUndecoded() bool {
	top := b.stack.top()

	return top != nil && top.undecoded
}

func (b *builder) surroundings() surroundings {
	top := b.stack.top()
	if top == nil {
		return surroundings{}
	}

	return top.surroundings
}

func (b *builder) children() *[]Node {
	top := b.stack.top()
	if top == nil {
		return &b.roots
	}

	return top.children
}

func (b *builder) currentName() string {
	if b.current == nil {
		return ""
	}

	return b.current.name
}

func (b *builder) atDocumentLevel() bool {
	current := b.currentName()

	return current == "" || current == documentElement
}

func (b *builder) named(written, name string) bool {
	if b.dialect.Names == Fold {
		return asciiEqualFold(written, name)
	}

	return written == name
}

func (b *builder) namespaceOf(written string) namespace {
	if b.rules.namespaceOf != nil {
		return b.rules.namespaceOf(b, written)
	}

	if !b.readsAsHTML(b.current, written) {
		return b.current.space
	}

	switch {
	case b.named(written, svgElement):
		return svgNamespace
	case b.named(written, mathElement):
		return mathNamespace
	default:
		return htmlNamespace
	}
}

func (b *builder) readsAsHTML(current *frame, written string) bool {
	switch {
	case current == nil || !current.foreign() || current.integratesHTML:
		return true
	case current.integratesText():
		return !b.named(written, "mglyph") && !b.named(written, "malignmark")
	default:
		return current.space == mathNamespace && current.name == annotationXMLElement &&
			b.named(written, svgElement)
	}
}

func (b *builder) checkMarkupInText(at Span) {
	if b.current != nil && b.current.readAsText {
		b.report(at.Start, at.End, ErrMarkupInRawText)
	}
}

func (b *builder) renderedElsewhere() bool {
	top := b.stack.top()

	return top != nil && top.elsewhere
}

func (b *builder) addText(text *token) {
	b.checkPresetText(text.Span)

	if strings.TrimLeft(text.text, spaceCharacters) != "" && !b.renderedElsewhere() {
		b.bodyStarted = b.bodyStarted || b.atDocumentLevel()
		b.headable = false
		b.checkContent(text.Span)
		b.checkTextPosition(text)
	}

	previous := b.lastText()
	if previous == nil || previous.End != text.Start {
		b.appendChild(&Text{Span: text.Span, Text: text.text})

		return
	}

	if b.merged != previous {
		b.merged = previous
		b.mergedText.Reset()
		b.mergedText.WriteString(previous.Text)
	}

	b.mergedText.WriteString(text.text)
	previous.End = text.End
	previous.Text = b.mergedText.String()
}

func (b *builder) lastText() *Text {
	children := b.children()
	if children == nil || len(*children) == 0 {
		return nil
	}

	text, ok := (*children)[len(*children)-1].(*Text)
	if !ok {
		return nil
	}

	return text
}

func (b *builder) addDoctype(doctype *token) {
	if b.started || !b.stack.empty() {
		b.report(doctype.Start, doctype.End, ErrMisplacedDoctype)
	}

	b.doctypeSeen = true
	b.appendChild(&Doctype{Span: doctype.Span})
}

func (b *builder) addExpression(expression *Expression) {
	if !expression.Empty {
		b.started = true
		b.headable = false
	}

	b.checkPresetText(expression.Span)

	b.appendChild(expression)
}

func (b *builder) elementName(written string, space namespace) string {
	if b.dialect.Names != Fold {
		return written
	}

	return foldedName(written, space)
}

func foldedName(written string, space namespace) string {
	name := asciiLower(written)
	if space == svgNamespace {
		return adjustedSVGName(name)
	}

	return name
}

func (b *builder) startTag(open *token) {
	if open.name == "" {
		b.openFragment(open)

		return
	}

	reported := len(b.errors)

	b.checkMarkupInText(open.Span)

	space := b.namespaceOf(open.name)
	name := b.elementName(open.name, space)
	rendering := b.rendering(b.tagOf(name, open, space))
	browserName, emptied := name, false

	if b.dialect.BrowserRepairs && rendering == RenderedAsWritten {
		b.checkNameStart(open)

		if repaired := b.repairNamespace(open, space); repaired != space {
			space = repaired
			name = b.elementName(open.name, space)
			rendering = b.rendering(b.tagOf(name, open, space))
		}

		browserName, emptied = b.repairOpening(open, name, space)
	}

	b.closeOmittedEnd(open, name, space, reported)

	if rendering != RenderedElsewhere {
		b.checkContent(open.Span)
	}

	if b.openElement(name, browserName, open, space, rendering) && emptied {
		b.markClosed(b.current)
	}
}

func (b *builder) checkNameStart(open *token) {
	if !isLetter(open.name[0]) {
		b.report(open.Start, open.Start+len("<"), ErrInvalidFirstCharacterOfTagName)
	}
}

func (b *builder) repairOpening(open *token, name string, space namespace) (string, bool) {
	browserName := b.browserName(name, open.name, space)
	if space != htmlNamespace && !b.readsAsHTML(b.current, open.name) {
		return browserName, false
	}

	emptied := b.repair(browserName, open)
	b.trackDocument(browserName)

	return browserName, emptied
}

func (b *builder) openFragment(open *token) {
	opened := b.stack.spare()
	*opened = frame{
		element:   &Element{Span: open.Span, OpenEnd: open.End},
		children:  b.children(),
		content:   b.mode(),
		fragment:  true,
		verbatim:  b.inVerbatim(),
		undecoded: b.inUndecoded(),
	}
	b.push(opened)
}

func (b *builder) tagOf(name string, open *token, space namespace) *Tag {
	return &Tag{
		Name:       name,
		Attributes: open.attributes,
		Root:       b.atRoot(),
		Verbatim:   b.inVerbatim(),
		Foreign:    space != htmlNamespace,
	}
}

func (b *builder) openElement(
	name, browserName string,
	open *token,
	space namespace,
	rendering Rendering,
) bool {
	tag := b.tagOf(name, open, space)
	tag.Rendering = rendering
	content := b.dialect.content(tag)
	element := &Element{
		Span:        open.Span,
		Name:        name,
		NameSpan:    open.nameSpan,
		OpenEnd:     open.End,
		SelfClosing: open.selfClosing,
		Attributes:  open.attributes,
		Comments:    open.comments,
		Content:     content,
		Parent:      b.parent,
	}

	adoptNested(element)

	if b.rules.startTag != nil {
		b.rules.startTag(b, element)
	}

	b.appendChild(element)

	if content == Void {
		return false
	}

	if open.selfClosing {
		if !b.closesItself(tag) {
			b.report(open.Start, open.End, ErrNonVoidHTMLElementStartTagWithTrailingSolidus)
		}

		return false
	}

	b.markVerbatim(element, tag)

	result := b.frameOf(element, open, b.inVerbatim() || b.dialect.verbatim(tag))
	result.opener = b.current
	result.nesting = b.nesting
	result.name = browserName
	result.rendering = rendering
	result.space = space
	result.elsewhere = rendering == RenderedElsewhere || b.renderedElsewhere()
	result.readAsText = b.readsAsText(tag, content, rendering)
	result.integratesHTML = isHTMLIntegrationPoint(browserName, space, element.Attributes)
	b.readsLikeBrowser(result, tag, rendering)

	if b.dialect.BrowserRepairs {
		result.scopes = scopesOf(result)
	}

	b.push(result)
	b.current, b.parent = result, element
	b.scriptComment = false

	if space == htmlNamespace && b.dropsLeadingLineBreak(name) {
		b.skipLineBreak()
	}

	return true
}

func (b *builder) markVerbatim(element *Element, tag *Tag) {
	if !b.expressions.interpolation.Decoded || b.inVerbatim() || !b.dialect.verbatim(tag) {
		return
	}

	if b.verbatimElements == nil {
		b.verbatimElements = map[*Element]bool{}
	}

	b.verbatimElements[element] = true
}

func (b *builder) readsLikeBrowser(result *frame, tag *Tag, rendering Rendering) {
	if !b.dialect.BrowserRepairs || rendering != RenderedAsWritten || result.content.rawEnd == "" {
		return
	}

	result.content.scriptEscapes = result.element.Content == RawText &&
		result.name == scriptElement

	if browser := htmlContent(*tag); b.dialect.Names != Fold &&
		(browser == RawText || browser == EscapableRawText) {
		result.content.browserEnd = true
	}
}

func (b *builder) closesItself(tag *Tag) bool {
	return b.dialect.SelfClosing == nil || b.dialect.SelfClosing(*tag)
}

func (b *builder) readsAsText(tag *Tag, content Content, rendering Rendering) bool {
	if !b.dialect.BrowserRepairs || rendering != RenderedAsWritten || content != Normal {
		return false
	}

	browser := htmlContent(*tag)

	return browser != Normal && browser != Void && !asciiEqualFold(tag.Name, noscriptElement)
}

func adoptNested(element *Element) {
	for _, attribute := range element.Attributes {
		if attribute.Expression != nil {
			adopt(attribute.Expression.Children, element)
		}
	}
}

func adopt(nodes []Node, parent *Element) {
	for _, node := range nodes {
		switch current := node.(type) {
		case *Element:
			current.Parent = parent
		case *Expression:
			adopt(current.Children, parent)
		default:
		}
	}
}

func (b *builder) skipLineBreak() {
	if b.peek(0) == '\r' {
		b.pos++
	}

	if b.peek(0) == '\n' {
		b.pos++
	}
}

func (b *builder) normalMode(verbatim bool) readMode {
	return readMode{
		markup:      true,
		references:  true,
		expressions: !verbatim && b.expressions.opens != nil,
		blocks:      !verbatim && b.blocks != nil,
	}
}

func (b *builder) frameOf(element *Element, open *token, verbatim bool) *frame {
	result := b.stack.spare()
	*result = frame{
		element:   element,
		children:  &element.Children,
		verbatim:  verbatim,
		undecoded: b.inUndecoded() || b.decodesNothingWithin(element),
		content:   b.normalMode(verbatim),
	}

	if element.Content == Opaque {
		result.children = nil
	}

	switch element.Content {
	case RawText, Opaque:
		result.content = readMode{
			rawEnd:   open.name,
			exactEnd: element.Content == RawText && b.rules.exactRawEnd && !b.atRoot(),
		}
	case EscapableRawText:
		result.content = readMode{
			rawEnd:      open.name,
			references:  true,
			expressions: result.content.expressions,
		}
	case PlainText:
		result.content = readMode{}
	case Normal, Void:
	}

	return result
}

func (b *builder) closeOmittedEnd(open *token, name string, space namespace, reported int) {
	top := b.stack.top()
	if top == nil || !top.holdsElement() {
		return
	}

	ends, parent := &b.dialect.ImpliedEnds, top.element.Name
	if ends.HTMLNames {
		if space != htmlNamespace || top.foreign() {
			return
		}

		parent, name = asciiLower(parent), asciiLower(name)
	}

	if !slices.Contains(ends.Closes[parent], name) {
		return
	}

	code := ErrImpliedEnd
	if parent == "p" {
		code = ErrImpliedParagraphEnd
	}

	if !slices.Contains(b.errors[reported:], Error{Span: open.Span, Code: code}) {
		b.report(open.Start, open.End, code)
	}

	b.pop(open.Start, nil)
}

func (b *builder) markClosed(target *frame) bool {
	if target.nesting != b.nesting {
		return false
	}

	for b.current != nil {
		closed := b.current
		closed.closed = true
		b.current = closed.opener
		b.headClosed = b.headClosed || closed.is(headElement)

		if closed == target {
			return true
		}
	}

	return false
}

func (b *builder) endTagToken(closing *token) {
	if closing.name == "" {
		b.closeFragment(closing)

		return
	}

	space := b.namespaceOf(closing.name)
	name := b.elementName(closing.name, space)

	tag := &Tag{
		Name:     name,
		Root:     b.atRoot(),
		Verbatim: b.inVerbatim(),
		Foreign:  space != htmlNamespace,
	}
	if b.dialect.content(tag) == Void {
		b.report(closing.Start, closing.End, ErrVoidEndTag)

		return
	}

	index := b.openElementIndex(name)
	if index < 0 {
		b.report(closing.Start, closing.End, ErrEndTagWithoutOpenElement)

		return
	}

	if slices.ContainsFunc(b.stack.frames[index+1:], func(open *frame) bool {
		return !open.closed
	}) {
		b.report(closing.Start, closing.End, ErrMisnestedEndTag)
	}

	b.popAbove(index, closing.Start)

	target := b.stack.top()
	endTag := closing.Span
	b.pop(closing.End, &endTag)

	b.documentEnd = b.documentEnd || target.is(bodyElement) || target.is(documentElement)
	b.framesetEnd = b.framesetEnd || target.is(framesetElement)
}

func (b *builder) closeFragment(closing *token) {
	top := b.stack.top()
	if top == nil || !top.fragment {
		b.report(closing.Start, closing.End, ErrEndTagWithoutOpenElement)

		return
	}

	endTag := closing.Span
	b.pop(closing.End, &endTag)
}
