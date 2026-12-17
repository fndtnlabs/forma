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

type frame struct {
	element    *Element
	block      *Block
	opener     *frame
	implied    string
	name       string
	content    readMode
	rendering  Rendering
	space      namespace
	nesting    int
	fragment   bool
	verbatim   bool
	elsewhere  bool
	readAsText bool
	closed     bool
}

type builder struct {
	source        string
	dialect       *Dialect
	expressions   expressionSyntax
	blocks        *blockSyntax
	rules         presetRules
	scanner       *jsscan.Scanner
	pos           int
	errors        []Error
	stack         []*frame
	enclosing     []*frame
	roots         []Node
	nesting       int
	outer         *Element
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
}

func newBuilder(source string, dialect *Dialect) *builder {
	parser := &builder{
		source:      source,
		dialect:     dialect,
		headable:    true,
		expressions: expressionsOf(dialect.Expressions),
	}

	if dialect.rules != nil {
		parser.rules = *dialect.rules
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

	stack, roots, outer, enclosing := b.stack, b.roots, b.outer, b.enclosing
	inTag, wasIsolated, wasVerbatim := b.inTag, b.isolated, b.nestedVerbatim
	b.nestedVerbatim = b.inVerbatim()

	switch {
	case inTag:
		b.outer, b.enclosing = nil, nil
	case isolated:
		b.outer, b.enclosing = b.parent(), nil
	default:
		b.outer, b.enclosing = b.parent(), append(b.enclosing, stack...)
	}

	b.stack, b.roots, b.inTag, b.isolated = nil, nil, false, wasIsolated || isolated
	b.nesting++

	read()

	nested := b.roots
	b.stack, b.roots, b.outer, b.enclosing = stack, roots, outer, enclosing
	b.inTag, b.isolated, b.nestedVerbatim = inTag, wasIsolated, wasVerbatim
	b.nesting--

	return nested, true
}

func (b *builder) current() *frame {
	open := innermostElement(b.stack)
	if open == nil {
		open = innermostElement(b.enclosing)
	}

	for open != nil && open.closed {
		open = open.opener
	}

	return open
}

func (b *builder) top() *frame {
	if len(b.stack) == 0 {
		return nil
	}

	return b.stack[len(b.stack)-1]
}

func (b *builder) mode() readMode {
	if top := b.top(); top != nil {
		return top.content
	}

	return b.normalMode(b.nestedVerbatim)
}

func (b *builder) atRoot() bool {
	return len(b.stack) == 0 && b.nesting == 0
}

func (b *builder) within(match func(element *Element) bool) bool {
	return slices.ContainsFunc(b.stack, func(open *frame) bool {
		return open.block == nil && match(open.element)
	})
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

func (b *builder) pop(end int, endTag *Span) {
	top := b.top()
	b.stack = b.stack[:len(b.stack)-1]

	if top.block != nil {
		closeBlock(top.block, end, endTag)

		return
	}

	element := top.element

	if top.fragment {
		for _, child := range element.Children {
			b.appendChild(child)
		}

		return
	}

	element.End = end
	element.EndTag = endTag

	if top.is(headElement) {
		b.headClosed = true
	}

	if b.rules.closed != nil {
		b.rules.closed(b, element)
	}
}

func (b *builder) finish() {
	for top := b.top(); top != nil; top = b.top() {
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

		if b.nesting > 0 && len(b.stack) == 0 {
			return
		}
	}
}

func (open *frame) holdsElement() bool {
	return !open.fragment && open.block == nil
}

func (open *frame) foreign() bool {
	return open.space != htmlNamespace
}

func (open *frame) is(name string) bool {
	return open.space == htmlNamespace && open.name == name
}

func (open *frame) integratesHTML() bool {
	return isHTMLIntegrationPoint(open.name, open.space, open.element.Attributes)
}

func (open *frame) integratesText() bool {
	return open.space == mathNamespace && isMathMLTextIntegrationPoint(open.name)
}

func (open *frame) opening() Span {
	if open.block != nil {
		return Span{open.block.Start, open.block.Branches[0].OpenEnd}
	}

	return Span{open.element.Start, open.element.OpenEnd}
}

func innermostElement(frames []*frame) *frame {
	for _, open := range slices.Backward(frames) {
		if open.holdsElement() {
			return open
		}
	}

	return nil
}

func (b *builder) inVerbatim() bool {
	top := b.top()
	if top == nil {
		return b.nestedVerbatim
	}

	return top.verbatim
}

func (b *builder) parent() *Element {
	for _, open := range slices.Backward(b.stack) {
		if open.holdsElement() {
			return open.element
		}
	}

	return b.outer
}

func (b *builder) children() *[]Node {
	top := b.top()

	switch {
	case top == nil:
		return &b.roots
	case top.block != nil:
		return &top.block.Branches[len(top.block.Branches)-1].Children
	case top.element.Content == Opaque:
		return nil
	default:
		return &top.element.Children
	}
}

func (b *builder) currentName() string {
	if current := b.current(); current != nil {
		return current.name
	}

	return ""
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

	if current := b.current(); !b.readsAsHTML(current, written) {
		return current.space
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
	case current == nil || !current.foreign() || current.integratesHTML():
		return true
	case current.integratesText():
		return !b.named(written, "mglyph") && !b.named(written, "malignmark")
	default:
		return current.space == mathNamespace && current.name == annotationXMLElement &&
			b.named(written, svgElement)
	}
}

func (b *builder) checkMarkupInText(at Span) {
	if current := b.current(); current != nil && current.readAsText {
		b.report(at.Start, at.End, ErrMarkupInRawText)
	}
}

func (b *builder) renderedElsewhere() bool {
	top := b.top()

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
	if b.started || len(b.stack) > 0 {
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
		b.markClosed(b.top())
	}
}

func (b *builder) repairOpening(open *token, name string, space namespace) (string, bool) {
	browserName := b.browserName(name, open.name, space)
	if space != htmlNamespace && !b.readsAsHTML(b.current(), open.name) {
		return browserName, false
	}

	emptied := b.repair(browserName, open)
	b.trackDocument(browserName)

	return browserName, emptied
}

func (b *builder) openFragment(open *token) {
	b.stack = append(b.stack, &frame{
		element:  &Element{Span: open.Span, OpenEnd: open.End},
		content:  b.mode(),
		fragment: true,
		verbatim: b.inVerbatim(),
	})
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
		Parent:      b.parent(),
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
	result.opener = b.current()
	result.nesting = b.nesting
	result.name = browserName
	result.rendering = rendering
	result.space = space
	result.elsewhere = rendering == RenderedElsewhere || b.renderedElsewhere()
	result.readAsText = b.readsAsText(tag, content, rendering)
	b.readsLikeBrowser(result, tag, rendering)
	b.stack = append(b.stack, result)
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
	result := &frame{element: element, verbatim: verbatim, content: b.normalMode(verbatim)}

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
	top := b.top()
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

	for open := b.current(); open != nil; open = open.opener {
		open.closed = true
		b.headClosed = b.headClosed || open.is(headElement)

		if open == target {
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

	index := b.innermostOpen(func(open *frame) bool {
		return open.block == nil && b.sameName(open.element.Name, name)
	})
	if index < 0 {
		b.report(closing.Start, closing.End, ErrEndTagWithoutOpenElement)

		return
	}

	if slices.ContainsFunc(b.stack[index+1:], func(open *frame) bool {
		return !open.closed
	}) {
		b.report(closing.Start, closing.End, ErrMisnestedEndTag)
	}

	for index < len(b.stack)-1 {
		b.pop(closing.Start, nil)
	}

	target := b.top()
	endTag := closing.Span
	b.pop(closing.End, &endTag)

	b.documentEnd = b.documentEnd || target.is(bodyElement) || target.is(documentElement)
	b.framesetEnd = b.framesetEnd || target.is(framesetElement)
}

func (b *builder) innermostOpen(match func(open *frame) bool) int {
	for index, open := range slices.Backward(b.stack) {
		if open.fragment {
			return -1
		}

		if match(open) {
			return index
		}
	}

	return -1
}

func (b *builder) closeFragment(closing *token) {
	top := b.top()
	if top == nil || !top.fragment {
		b.report(closing.Start, closing.End, ErrEndTagWithoutOpenElement)

		return
	}

	endTag := closing.Span
	b.pop(closing.End, &endTag)
}
