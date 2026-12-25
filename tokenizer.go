package forma

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	spaceCharacters       = " \t\n\f\r"
	byteOrderMark         = "\uFEFF"
	commentOpen           = "<!--"
	commentClose          = "-->"
	incorrectCommentClose = "--!>"
	doctypeKeyword        = "doctype"
	cdataOpen             = "<![CDATA["
	cdataClose            = "]]>"
	attributeNameStop     = "/>="
	attributeNameQuotes   = `"'<`
	unquotedValueStops    = "\"'<=`"
	spaceBits             = 1<<' ' | 1<<'\t' | 1<<'\n' | 1<<'\f' | 1<<'\r'
	linearKeys            = 8
)

type tokenKind int

const (
	tokenEOF tokenKind = iota
	tokenText
	tokenStart
	tokenEnd
	tokenComment
	tokenDoctype
	tokenExpression
	tokenBlock
)

type token struct {
	Span

	kind        tokenKind
	name        string
	nameSpan    Span
	attributes  []Attribute
	verbatim    bool
	selfClosing bool
	text        string
	expression  *Expression
	block       *blockTag
	comments    []*Comment
}

type readMode struct {
	rawEnd        string
	exactEnd      bool
	markup        bool
	references    bool
	expressions   bool
	blocks        bool
	scriptEscapes bool
	browserEnd    bool
}

func (b *builder) report(start, end int, code ErrorCode) {
	b.errors = append(b.errors, Error{Span: Span{start, end}, Code: code})
}

func (b *builder) peek(offset int) byte {
	return b.byteAt(b.pos + offset)
}

func (b *builder) byteAt(offset int) byte {
	if offset >= len(b.source) {
		return 0
	}

	return b.source[offset]
}

func (b *builder) next(content readMode) token {
	start := b.pos

	switch {
	case b.pos >= len(b.source):
		return token{Span: Span{start, start}, kind: tokenEOF}
	case b.rawEndAhead(&content):
		return b.rawEndTag(&content)
	case content.markup && b.peek(0) == '<':
		if markup, ok := b.markup(); ok {
			return markup
		}

		b.pos = start
	case b.opensBlock(&content):
		return b.blocks.read(b)
	case content.expressions && b.expressions.opens(b):
		expression := b.expressions.read(b, content)

		return token{Span: expression.Span, kind: tokenExpression, expression: expression}
	default:
	}

	return b.textRun(content)
}

func (b *builder) tagSpace(offset int) int {
	switch {
	case offset >= len(b.source) || b.source[offset] > ' ' && b.source[offset] < utf8.RuneSelf:
		return 0
	case b.dialect.TagSpace != nil:
		return b.spaceWidth(offset, b.dialect.TagSpace)
	case isSpace(b.source[offset]):
		return 1
	default:
		return 0
	}
}

func (b *builder) directiveOf(name string) *Directive {
	for index := range b.dialect.Directives {
		if directive := &b.dialect.Directives[index]; strings.HasPrefix(name, directive.Prefix) {
			return directive
		}
	}

	return nil
}

func (b *builder) settleLexedValue(written *Attribute, value Span) {
	written.ValueSpan = value

	if b.expressions.interpolation.Attributes {
		b.interpolateValue(written, value)

		return
	}

	written.Value = b.decode(value.Start, value.End, inAttribute)
}

func (b *builder) reportNulls() {
	for offset := range len(b.source) {
		if b.source[offset] == 0 {
			b.report(offset, offset+1, ErrUnexpectedNullCharacter)
		}
	}
}

func (b *builder) rawEndTag(content *readMode) token {
	if b.rules.rawEnd == nil {
		closing, _ := b.endTag()

		return closing
	}

	start := b.pos
	b.pos += b.rules.rawEnd(b, content.rawEnd)

	return token{Span: Span{start, b.pos}, kind: tokenEnd, name: b.stack.top().element.Name}
}

func (b *builder) stopsText(content readMode) bool {
	switch {
	case content.expressions && b.expressions.opens(b), b.breaksText(&content):
		return true
	case content.rawEnd != "":
		return b.rawEndAhead(&content)
	default:
		return content.markup && b.peek(0) == '<'
	}
}

func (b *builder) textRun(content readMode) token {
	start := b.pos

	for b.pos < len(b.source) && (b.pos == start || !b.stopsText(content)) {
		b.checkText(content)
		b.pos++
	}

	text := b.source[start:b.pos]
	if content.references {
		text = b.decode(start, b.pos, inText)
	}

	return token{Span: Span{start, b.pos}, kind: tokenText, text: text}
}

func (b *builder) checkText(content readMode) {
	if content.expressions && b.expressions.javaScript && b.peek(0) == '}' {
		b.report(b.pos, b.pos+1, ErrUnexpectedCloseBrace)

		return
	}

	if content.browserEnd || content.scriptEscapes {
		b.checkRawText(&content)
	}
}

func (b *builder) checkRawText(content *readMode) {
	if content.browserEnd && b.peek(0) == '<' && b.tagAhead("</", content.rawEnd) {
		b.report(b.pos, b.pos+len("</")+len(content.rawEnd), ErrMarkupInRawText)
	}

	if !content.scriptEscapes {
		return
	}

	rest := b.source[b.pos:]

	switch {
	case strings.HasPrefix(rest, commentClose):
		b.scriptComment = false
	case strings.HasPrefix(rest, commentOpen):
		b.scriptComment = true
	case b.scriptComment && b.tagAhead("<", "script"):
		b.report(b.pos, b.pos+len("<script"), ErrScriptInScriptComment)
	default:
	}
}

func (b *builder) tagAhead(opener, name string) bool {
	end := b.pos + len(opener) + len(name)
	if end > len(b.source) || !strings.HasPrefix(b.source[b.pos:], opener) ||
		!asciiEqualFold(b.source[b.pos+len(opener):end], name) {
		return false
	}

	return end < len(b.source) &&
		(isSpace(b.source[end]) || b.source[end] == '/' || b.source[end] == '>')
}

func (b *builder) rawEndAhead(content *readMode) bool {
	switch name := content.rawEnd; {
	case name == "" || b.peek(0) != '<':
		return false
	case b.rules.rawEnd != nil:
		return b.rules.rawEnd(b, name) > 0
	case content.exactEnd:
		return strings.HasPrefix(b.source[b.pos:], "</"+name+">")
	default:
		return b.endTagAhead(name)
	}
}

func (b *builder) endTagAhead(name string) bool {
	end := b.pos + len("</") + len(name)
	if end >= len(b.source) || !strings.HasPrefix(b.source[b.pos:], "</") {
		return false
	}

	return b.sameName(name, b.source[b.pos+len("</"):end]) &&
		(b.atTagSpace(end) || b.source[end] == '/' || b.source[end] == '>')
}

func (b *builder) sameName(open, closing string) bool {
	if b.dialect.Names == Exact {
		return open == closing
	}

	return asciiEqualFold(open, closing)
}

func (b *builder) comparableName(name string) string {
	if b.dialect.Names == Exact {
		return name
	}

	return asciiLower(name)
}

func (b *builder) markup() (token, bool) {
	start := b.pos
	inCode := b.codeTag
	gap := b.codeTagSpace()

	switch next := b.peek(1 + gap); {
	case b.pos+1 >= len(b.source):
		b.report(start, start+1, ErrEOFBeforeTagName)
	case next == '!':
		return b.declaration(), true
	case next == '?':
		b.report(start, start+len("<?"), ErrUnexpectedQuestionMarkInsteadOfTagName)

		return b.bogusComment(start), true
	case next == '/':
		return b.endTag()
	case isLetter(next), inCode && b.startsIdentifier(len("<")+gap):
		b.pos += len("<") + gap

		return b.tag(start, tokenStart), true
	case next == '>' && b.dialect.Fragments:
		b.pos += len("<>") + gap

		return token{Span: Span{start, b.pos}, kind: tokenStart}, true
	default:
		b.report(start, start+1, ErrInvalidFirstCharacterOfTagName)
	}

	return token{}, false
}

func (b *builder) codeTagSpace() int {
	if !b.codeTag {
		return 0
	}

	b.codeTag = false

	return b.gapBeforeName("<")
}

func (b *builder) endTag() (token, bool) {
	start := b.pos
	gap := b.endTagSpace()

	switch next := b.peek(len("</") + gap); {
	case isLetter(next), b.rules.jsxNames && b.startsIdentifier(len("</")+gap):
		b.pos += len("</") + gap
		closing := b.tag(start, tokenEnd)

		if len(closing.attributes) > 0 {
			b.report(closing.attributes[0].Start, closing.End, ErrEndTagWithAttributes)
		}

		if closing.selfClosing {
			b.report(start, closing.End, ErrEndTagWithTrailingSolidus)
		}

		return closing, true
	case next == '>' && b.dialect.Fragments:
		b.pos += len("</>") + gap

		return token{Span: Span{start, b.pos}, kind: tokenEnd}, true
	case next == '>':
		b.pos += len("</>")
		b.report(start, b.pos, ErrMissingEndTagName)

		return token{Span: Span{start, b.pos}, kind: tokenComment}, true
	case b.pos+len("</") >= len(b.source):
		b.report(start, len(b.source), ErrEOFBeforeTagName)

		return token{}, false
	default:
	}

	_, width := utf8.DecodeRuneInString(b.source[b.pos+len("</"):])
	b.report(start, start+len("</")+width, ErrInvalidFirstCharacterOfTagName)

	return b.bogusComment(start), true
}

func (b *builder) endTagSpace() int {
	if !b.rules.solidusSpace || b.peek(len("</")) == '/' {
		return 0
	}

	return b.gapBeforeName("</")
}

func (b *builder) gapBeforeName(opener string) int {
	from := b.pos + len(opener)
	next := b.codeScanner().TriviaEnd(from)

	if b.startsIdentifier(next-b.pos) || b.byteAt(next) == '>' && b.dialect.Fragments {
		return next - from
	}

	return 0
}

func (b *builder) startsIdentifier(offset int) bool {
	character, _ := utf8.DecodeRuneInString(b.source[min(b.pos+offset, len(b.source)):])

	return character == '$' || character == '_' || jsscan.IsIDStart(character)
}

func (b *builder) tag(start int, kind tokenKind) token {
	nameStart := b.pos
	b.inTag = true

	defer func() {
		b.inTag = false
		b.plainTag = false
	}()

	b.pos = b.tagNameEnd(nameStart)

	result := token{
		Span:     Span{start, start},
		kind:     kind,
		name:     b.source[nameStart:b.pos],
		nameSpan: Span{nameStart, b.pos},
	}

	b.plainTag = kind == tokenStart && b.rules.plainTag != nil && b.rules.plainTag(b, result.name)
	comments := (kind == tokenStart || b.rules.jsxNames) && b.dialect.TagComments && !b.plainTag

	if kind == tokenStart && b.rules.tagTypeArguments {
		b.skipAttributeSeparators(&result, comments)
		b.skipTagTypeArguments()
	}

	b.readAttributes(&result, comments)

	return result
}

func (b *builder) tagNameEnd(end int) int {
	if b.rules.jsxNames {
		return b.memberNameEnd(end)
	}

	for end < len(b.source) && !b.endsTagName(end) {
		end++
	}

	return end
}

func (b *builder) memberNameEnd(start int) int {
	end := b.jsxNameEnd(start)

	name := b.source[start:end]
	if strings.HasSuffix(name, ".") && !strings.Contains(name, ":") {
		b.report(start, end, ErrInvalidTagName)
	}

	return end
}

func (b *builder) jsxNameEnd(start int) int {
	for end := jsscan.JSXNameEnd(b.source, start); ; {
		next := b.codeScanner().TriviaEnd(end)
		memberEnd := jsscan.JSXNameEnd(b.source, next)

		if memberEnd == next || (b.source[end-1] == '.') == (b.source[next] == '.') {
			return end
		}

		end = memberEnd
	}
}

func (b *builder) endsTagName(offset int) bool {
	return b.atTagSpace(offset) || b.source[offset] == '/' || b.source[offset] == '>' ||
		strings.IndexByte(b.rules.tagNameStop, b.source[offset]) >= 0
}

func (b *builder) readAttributes(result *token, comments bool) {
	var keys map[string]bool

	for separated := true; ; {
		separated = b.skipAttributeSeparators(result, comments) || separated

		if b.closesTag(result) {
			result.End = b.pos

			return
		}

		if b.skipUnexpectedSolidus() {
			separated = true

			continue
		}

		if !separated {
			b.report(b.pos, b.pos, ErrMissingWhitespaceBetweenAttributes)
		}

		keys = b.addAttribute(result, keys)
		separated = false
	}
}

func (b *builder) skipAttributeSeparators(result *token, comments bool) bool {
	skipped := b.skipTagSpace()

	for comments && b.tagComment(result) {
		b.skipTagSpace()

		skipped = true
	}

	return skipped
}

func (b *builder) skipUnexpectedSolidus() bool {
	if b.peek(0) != '/' {
		return false
	}

	if b.pos+1 < len(b.source) {
		b.report(b.pos, b.pos+1, ErrUnexpectedSolidusInTag)
	}

	b.pos++

	return true
}

func (b *builder) tagComment(result *token) bool {
	start := b.pos

	b.pos = b.tagCommentEnd(start)
	if b.pos == start {
		return false
	}

	result.comments = append(result.comments, &Comment{Span: Span{start, b.pos}})

	return true
}

func (b *builder) tagCommentEnd(start int) int {
	if b.rules.jsxNames {
		return b.codeScanner().CommentEnd(start)
	}

	rest, length := b.source[start:], 0

	switch {
	case strings.HasPrefix(rest, "//"):
		length = strings.IndexByte(rest, '\n')
	case strings.HasPrefix(rest, "/*"):
		length = strings.Index(rest[len("/*"):], "*/")
		if length >= 0 {
			length += len("/**/")
		}
	default:
	}

	if length < 0 {
		return len(b.source)
	}

	return start + length
}

func (b *builder) closesTag(open *token) bool {
	switch {
	case b.pos >= len(b.source):
		b.report(open.Start, b.pos, ErrEOFInTag)
	case b.peek(0) == '>':
		b.pos++
	case b.peek(0) == '/' && b.peek(1+b.solidusSpace()) == '>':
		b.pos += len("/>") + b.solidusSpace()
		open.selfClosing = true
	default:
		return false
	}

	return true
}

func (b *builder) solidusSpace() int {
	if !b.rules.solidusSpace {
		return 0
	}

	from := b.pos + len("/")

	return b.codeScanner().TriviaEnd(from) - from
}

func (b *builder) skipSpace() bool {
	start := b.pos

	for b.pos < len(b.source) && isSpace(b.source[b.pos]) {
		b.pos++
	}

	return b.pos > start
}

func (b *builder) atTagSpace(offset int) bool {
	character := b.source[offset]

	return (character <= ' ' || character >= utf8.RuneSelf) && b.tagSpace(offset) > 0
}

func (b *builder) skipTagSpace() bool {
	from := b.pos
	for width := b.tagSpace(b.pos); width > 0; width = b.tagSpace(b.pos) {
		b.pos += width
	}

	return b.pos > from
}

func (b *builder) addAttribute(result *token, keys map[string]bool) map[string]bool {
	result.attributes = append(result.attributes, Attribute{})
	written := &result.attributes[len(result.attributes)-1]
	b.attribute(written)

	if !result.verbatim {
		b.checkDirective(written)
	}

	result.verbatim = result.verbatim ||
		b.rules.verbatimAttribute != "" && written.Name == b.rules.verbatimAttribute

	if b.rules.attribute != nil {
		b.rules.attribute(b, written)
	}

	repeated, keys := b.repeatsKey(result.attributes, keys)
	if repeated {
		b.report(written.Start, written.End, ErrDuplicateAttribute)
	}

	return keys
}

func (b *builder) checkDirective(written *Attribute) {
	directive := b.directiveOf(written.Name)
	if directive == nil || b.plainTag || b.inVerbatim() {
		return
	}

	b.checkDirectiveName(written, directive)

	if directive.ExpressionValue && b.expressions.quotedValues {
		b.checkExpressionValue(written)
	}
}

func (b *builder) checkExpressionValue(written *Attribute) {
	if !written.HasValue || written.Expression != nil ||
		len(written.Parts) == 1 && isExpression(written.Parts[0]) {
		return
	}

	b.report(written.ValueSpan.Start, written.ValueSpan.End, ErrInvalidDirectiveValue)
}

func (b *builder) checkDirectiveName(written *Attribute, directive *Directive) {
	name := written.Name

	if rest := name[len(directive.Prefix):]; directive.Named &&
		(rest == "" || strings.IndexAny(rest, directive.NameEnd) == 0) {
		start := written.NameSpan.Start
		b.report(start, start+len(directive.Prefix), ErrMissingDirectiveName)
	}

	if directive.DynamicArgument &&
		strings.LastIndexByte(name, '[') > strings.LastIndexByte(name, ']') {
		b.report(written.NameSpan.Start, written.NameSpan.End, ErrMissingDynamicArgumentEnd)
	}
}

func (b *builder) repeatsKey(attributes []Attribute, keys map[string]bool) (bool, map[string]bool) {
	previous := attributes[:len(attributes)-1]
	key := b.duplicateKey(&attributes[len(previous)])

	switch {
	case key == "":
		return false, keys
	case len(previous) < linearKeys:
		for index := range previous {
			if b.duplicateKey(&previous[index]) == key {
				return true, keys
			}
		}

		return false, keys
	case keys == nil:
		keys = make(map[string]bool, len(attributes))
		for index := range previous {
			keys[b.duplicateKey(&previous[index])] = true
		}
	default:
	}

	repeated := keys[key]
	keys[key] = true

	return repeated, keys
}

func (b *builder) attribute(written *Attribute) {
	if b.peek(0) == '{' && b.expressions.attribute != nil && b.expressions.attribute(b, written) {
		return
	}

	b.namedAttribute(written)
}

func (b *builder) namedAttribute(written *Attribute) {
	start := b.pos

	if b.peek(0) == '=' {
		b.report(b.pos, b.pos+1, ErrUnexpectedEqualsSignBeforeAttributeName)
		b.pos++
	}

	b.attributeNameEnd()

	nameEnd := b.pos
	*written = Attribute{
		Span:      Span{start, nameEnd},
		Name:      b.source[start:nameEnd],
		NameSpan:  Span{start, nameEnd},
		ValueSpan: Span{nameEnd, nameEnd},
	}

	switch {
	case b.rules.jsxNames:
		b.pos = b.codeScanner().TriviaEnd(b.pos)
	case !b.plainTag:
		b.skipTagSpace()
	default:
	}

	if b.peek(0) != '=' {
		b.pos = nameEnd

		return
	}

	b.pos++
	b.skipTagSpace()

	written.HasValue = true
	b.attributeValue(written)
	written.End = b.pos
}

func (b *builder) attributeNameEnd() {
	if b.rules.attributeName != nil {
		b.rules.attributeName(b, b.pos)

		return
	}

	start, dynamic := b.pos, false

	for ; b.pos < len(b.source) && !b.endsAttributeName(b.pos); b.pos++ {
		switch character := b.source[b.pos]; {
		case character == '[':
			directive := b.directiveOf(b.source[start:b.pos])
			dynamic = directive != nil && directive.DynamicArgument
		case character == ']':
			dynamic = false
		case !dynamic && strings.IndexByte(attributeNameQuotes, character) >= 0:
			b.report(b.pos, b.pos+1, ErrUnexpectedCharacterInAttributeName)
		default:
		}
	}
}

func (b *builder) endsAttributeName(offset int) bool {
	return b.atTagSpace(offset) || strings.IndexByte(attributeNameStop, b.source[offset]) >= 0 ||
		b.expressions.javaScript && b.source[offset] == '{'
}

func (b *builder) attributeValue(written *Attribute) {
	switch {
	case b.expressions.value != nil && b.expressions.value(b, written):
	case b.rules.attributeValue != nil:
		b.rules.attributeValue(b, written)
	default:
		b.htmlValue(written)
	}
}

func (b *builder) htmlValue(written *Attribute) {
	start := b.pos

	switch quote := b.peek(0); {
	case quote == '"' || quote == '\'':
		b.settleLexedValue(written, b.quoted(quote))
	case quote == '>':
		written.ValueSpan = Span{start, start}

		b.report(b.pos, b.pos, ErrMissingAttributeValue)
	case b.expressions.javaScript && (quote == '{' || quote == '`'):
		written.Expression = b.codeValue(quote)
		written.ValueSpan = written.Expression.Span
	default:
		b.settleLexedValue(written, b.unquoted())
	}
}

func (b *builder) quoted(quote byte) Span {
	b.pos++
	start := b.pos

	end := strings.IndexByte(b.source[b.pos:], quote)
	if end < 0 {
		b.pos = len(b.source)

		return Span{start, b.pos}
	}

	b.pos += end + 1

	return Span{start, b.pos - 1}
}

func (b *builder) unquoted() Span {
	start := b.pos

	for b.pos < len(b.source) && !b.endsUnquotedValue(b.pos) {
		if strings.IndexByte(unquotedValueStops, b.source[b.pos]) >= 0 {
			b.report(b.pos, b.pos+1, ErrUnexpectedCharacterInUnquotedAttributeValue)
		}

		b.pos++
	}

	return Span{start, b.pos}
}

func (b *builder) endsUnquotedValue(offset int) bool {
	return b.atTagSpace(offset) || b.source[offset] == '>' ||
		b.expressions.javaScript && (b.source[offset] == '{' || b.source[offset] == '}')
}

func (b *builder) declaration() token {
	start := b.pos
	rest := b.source[b.pos+len("<!"):]

	switch {
	case strings.HasPrefix(rest, "--"):
		return b.comment(start)
	case len(rest) >= len(doctypeKeyword) &&
		strings.EqualFold(rest[:len(doctypeKeyword)], doctypeKeyword):
		return b.doctype(start)
	case strings.HasPrefix(b.source[start:], cdataOpen):
		return b.cdata(start)
	default:
	}

	b.report(start, start+len("<!"), ErrIncorrectlyOpenedComment)

	return b.bogusComment(start)
}

func (b *builder) bogusComment(start int) token {
	end := strings.IndexByte(b.source[b.pos:], '>')
	if end < 0 {
		b.pos = len(b.source)
	} else {
		b.pos += end + 1
	}

	return token{Span: Span{start, b.pos}, kind: tokenComment}
}

func (b *builder) comment(start int) token {
	b.pos = start + len(commentOpen)

	if b.peek(0) == '>' || b.peek(0) == '-' && b.peek(1) == '>' {
		b.pos += strings.IndexByte(b.source[b.pos:], '>') + 1
		b.report(start, b.pos, ErrAbruptClosingOfEmptyComment)

		return token{Span: Span{start, b.pos}, kind: tokenComment}
	}

	for ; b.pos < len(b.source); b.pos++ {
		if b.endsComment() {
			return token{Span: Span{start, b.pos}, kind: tokenComment}
		}
	}

	b.report(start, b.pos, ErrEOFInComment)

	return token{Span: Span{start, b.pos}, kind: tokenComment}
}

func (b *builder) endsComment() bool {
	rest := b.source[b.pos:]

	switch {
	case strings.HasPrefix(rest, commentClose):
		b.pos += len(commentClose)
	case strings.HasPrefix(rest, incorrectCommentClose):
		b.report(b.pos, b.pos+len(incorrectCommentClose), ErrIncorrectlyClosedComment)
		b.pos += len(incorrectCommentClose)
	case strings.HasPrefix(rest, commentOpen) && len(rest) > len(commentOpen) &&
		rest[len(commentOpen)] != '>':
		b.report(b.pos, b.pos+len(commentOpen), ErrNestedComment)

		return false
	default:
		return false
	}

	return true
}

func (b *builder) doctype(start int) token {
	b.pos = start + len("<!") + len(doctypeKeyword)

	if !b.skipSpace() && b.pos < len(b.source) && b.peek(0) != '>' {
		b.report(b.pos, b.pos, ErrMissingWhitespaceBeforeDoctypeName)
	}

	bogus := b.checkAfterDoctypeName(b.doctypeName(start))

	end := strings.IndexByte(b.source[b.pos:], '>')
	if end < 0 {
		if !bogus {
			b.report(start, len(b.source), ErrEOFInDoctype)
		}

		b.pos = len(b.source)

		return token{Span: Span{start, b.pos}, kind: tokenDoctype}
	}

	b.pos += end + 1

	return token{Span: Span{start, b.pos}, kind: tokenDoctype}
}

func (b *builder) doctypeName(start int) int {
	nameStart := b.pos
	for b.pos < len(b.source) && !isSpace(b.source[b.pos]) && b.source[b.pos] != '>' {
		b.pos++
	}

	if b.pos == nameStart && b.pos < len(b.source) {
		b.report(start, b.pos, ErrMissingDoctypeName)
	}

	return nameStart
}

func (b *builder) checkAfterDoctypeName(nameStart int) bool {
	name := b.source[nameStart:b.pos]
	bare := b.rules.bareDoctype

	if bare && strings.ContainsAny(name, "/\"'=") {
		b.report(nameStart, b.pos, ErrInvalidCharacterSequenceAfterDoctypeName)
	}

	b.skipSpace()

	if b.peek(0) == '>' || b.pos >= len(b.source) || !bare && legacyCompat(name, b.source[b.pos:]) {
		return false
	}

	b.report(b.pos, b.pos, ErrInvalidCharacterSequenceAfterDoctypeName)

	return true
}

func legacyCompat(name, rest string) bool {
	keyword := "system"
	if !asciiEqualFold(name, "html") || len(rest) < len(keyword) ||
		!asciiEqualFold(rest[:len(keyword)], keyword) {
		return false
	}

	identifier := strings.TrimLeft(rest[len(keyword):], spaceCharacters)
	if len(identifier) == len(rest)-len(keyword) || identifier == "" ||
		identifier[0] != '"' && identifier[0] != '\'' {
		return false
	}

	literal, after, closed := strings.Cut(identifier[1:], identifier[:1])

	return closed && literal == "about:legacy-compat" &&
		strings.HasPrefix(strings.TrimLeft(after, spaceCharacters), ">")
}

func (b *builder) cdata(start int) token {
	if b.current == nil || !b.current.foreign() || b.rules.rejectsCDATA {
		b.report(start, start+len(cdataOpen), ErrCDATAInHTMLContent)
		b.pos = start + len("<!")

		return b.bogusComment(start)
	}

	body := start + len(cdataOpen)

	end := strings.Index(b.source[body:], cdataClose)
	if end < 0 {
		b.report(start, len(b.source), ErrEOFInCDATA)
		b.pos = len(b.source)

		return token{Span: Span{start, b.pos}, kind: tokenText, text: b.source[body:]}
	}

	b.pos = body + end + len(cdataClose)

	return token{Span: Span{start, b.pos}, kind: tokenText, text: b.source[body : body+end]}
}

func isExpression(node Node) bool {
	_, ok := node.(*Expression)

	return ok
}

func settleValue(written *Attribute, parts []Node) {
	if slices.ContainsFunc(parts, isExpression) {
		written.Parts = parts

		return
	}

	for _, part := range parts {
		if text, ok := part.(*Text); ok {
			written.Value += text.Text
		}
	}
}

func containsAttribute(attributes []Attribute, name string) bool {
	for index := range attributes {
		if attributes[index].Name == name {
			return true
		}
	}

	return false
}
