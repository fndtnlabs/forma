package forma

import (
	"strings"
)

const (
	angularNonBindable = "ngNonBindable"
	angularQuotes      = "'\"`"
	angularNameEnd     = "/>='\"<"
	angularNameStop    = "='\"<"
)

// Angular returns a new [Dialect] of an Angular template, such as a .component.html file: exact
// names, comments between attributes, {{ }} interpolations found in decoded text, control-flow
// blocks, @let and ICU messages, and the parse-phase rules of Angular's template parser.
//
// The blocks are @if with @else if and @else, @for with @empty, @switch holding @case and
// @default, @defer with @placeholder, @loading and @error, @boundary with @error, @content, and
// the void @let and @default never. A branch follows the } of the branch before it, across the
// spaces and comments that it holds in [Branch.Leading]. Tags are read as Angular's lexer reads
// them: a name that starts with [ runs to its matching ], and U+00A0 is whitespace. Void, custom
// and foreign elements close themselves. The tree is built as written, without browser repairs;
// instead, a start tag that Angular lets close an open element reports implied-end or
// implied-paragraph-end. Inside ngNonBindable, only the checks past Angular's lexer are skipped.
func Angular() *Dialect {
	return &Dialect{
		Content: angularContent,
		Expressions: Interpolation{
			Open:       "{{",
			Close:      "}}",
			Attributes: true,
			Quotes:     angularQuotes,
			Comment:    "//",
			EndsAtTag:  true,
			Decoded:    true,
		},
		TagComments: true,
		TagSpace:    isAngularSpace,
		SelfClosing: htmlSelfClosing,
		ImpliedEnds: ImpliedEnds{Closes: angularImpliedEnds(), HTMLNames: true},
		Rendering:   angularRendering,
		rules:       angularRules(),
	}
}

func angularRules() presetRules {
	return presetRules{
		attribute:        checkAngularAttribute,
		startTag:         checkAngularStartTag,
		text:             checkAngularText,
		namespaceOf:      angularNamespace,
		attributeName:    readAttributeName,
		attributeValue:   angularValue,
		rawEnd:           angularRawEnd,
		undecodedWithin:  nonBindable,
		blocks:           angularBlockSyntax,
		tagNameStop:      angularNameStop,
		entities:         map[string]string{"ngsp;": "\uE500"},
		strictReferences: true,
	}
}

func angularImpliedEnds() map[string][]string {
	cells := []string{"td", "th"}
	terms := []string{"dt", "dd"}
	annotations := []string{"rb", "rt", rtcElement, "rp"}

	return map[string][]string{
		"p":             paragraphClosers(),
		theadElement:    {tbodyElement, tfootElement},
		tbodyElement:    {tbodyElement, tfootElement},
		tfootElement:    {tbodyElement},
		"tr":            {"tr"},
		"td":            cells,
		"th":            cells,
		"li":            {"li"},
		"dt":            terms,
		"dd":            terms,
		"rb":            annotations,
		"rt":            annotations,
		"rp":            annotations,
		rtcElement:      {"rb", rtcElement, "rp"},
		optgroupElement: {optgroupElement},
		optionElement:   {optionElement, optgroupElement},
	}
}

func angularContent(tag Tag) Content {
	switch angularLower(angularLocalName(tag.Name)) {
	case scriptElement, styleElement:
		return RawText
	case textareaElement:
		return EscapableRawText
	case titleElement:
		if angularPrefix(tag.Name) == svgElement {
			return Normal
		}

		return EscapableRawText
	default:
	}

	name := angularLower(tag.Name)
	if !tag.Foreign && (name == paramElement || isVoidElement(name)) {
		return Void
	}

	return Normal
}

func angularLower(name string) string {
	return asciiLower(strings.ReplaceAll(name, "\u212a", "k"))
}

func angularRendering(tag Tag) Rendering {
	if isAngularElement(angularLower(tag.Name)) {
		return RenderedAsWritten
	}

	return RenderedUnknown
}

func angularPrefix(name string) string {
	end := 0
	for end < len(name) && isAlphanumeric(name[end]) {
		end++
	}

	if end == 0 || end == len(name) || name[end] != ':' {
		return ""
	}

	return name[:end]
}

func angularLocalName(name string) string {
	if prefix := angularPrefix(name); prefix != "" {
		return name[len(prefix)+len(":"):]
	}

	return name
}

func angularNamespace(b *builder, name string) namespace {
	switch {
	case angularPrefix(name) == mathElement || angularLower(name) == mathElement:
		return mathNamespace
	case angularPrefix(name) != "" || name == foreignObjectElement ||
		angularLower(name) == svgElement:
		return svgNamespace
	default:
	}

	if b.current == nil || !b.current.foreign() ||
		angularLocalName(b.current.element.Name) == foreignObjectElement {
		return htmlNamespace
	}

	return b.current.space
}

func isAngularElement(name string) bool {
	switch name {
	case "a",
		"abbr",
		addressElement,
		"area",
		articleElement,
		asideElement,
		"audio",
		"b",
		baseElement,
		"bdi",
		"bdo",
		blockquoteElement,
		bodyElement,
		"br",
		buttonElement,
		"canvas",
		captionElement,
		"cite",
		"code",
		colElement,
		colgroupElement,
		"content",
		"data",
		"datalist",
		"dd",
		"del",
		"details",
		"dfn",
		dialogElement,
		"dir",
		divElement,
		"dl",
		"dt",
		"em",
		embedElement,
		fieldsetElement,
		"figcaption",
		"figure",
		fontElement,
		footerElement,
		formElement,
		frameElement,
		framesetElement,
		"geolocation",
		"h1",
		"h2",
		"h3",
		"h4",
		"h5",
		"h6",
		headElement,
		headerElement,
		hgroupElement,
		"hr",
		documentElement,
		"i",
		"iframe",
		imgElement,
		inputElement,
		"ins",
		"kbd",
		keygenElement,
		"label",
		"legend",
		"li",
		linkElement,
		listingElement,
		mainElement,
		"map",
		"mark",
		"marquee",
		mathElement,
		"media",
		menuElement,
		"menuitem",
		metaElement,
		"meter",
		navElement,
		noscriptElement,
		"object",
		"ol",
		optgroupElement,
		optionElement,
		"output",
		"p",
		paramElement,
		"picture",
		preElement,
		"progress",
		"q",
		"rb",
		"rp",
		"rt",
		rtcElement,
		rubyElement,
		"s",
		"samp",
		scriptElement,
		"search",
		sectionElement,
		selectElement,
		"selectedcontent",
		"slot",
		"small",
		"source",
		"span",
		"strong",
		styleElement,
		"sub",
		"summary",
		"sup",
		svgElement,
		tableElement,
		tbodyElement,
		"td",
		templateElement,
		textareaElement,
		tfootElement,
		"th",
		theadElement,
		"time",
		titleElement,
		"tr",
		"track",
		"u",
		"ul",
		"unknown",
		"var",
		"video",
		"wbr":
		return true
	default:
		return false
	}
}

func checkAngularStartTag(b *builder, element *Element) {
	if name := element.Name; angularPrefix(name) != "" && angularLocalName(name) == "" {
		b.report(element.NameSpan.Start, element.NameSpan.End, ErrInvalidTagName)
	}

	if inSwitch(b) {
		b.report(element.Start, element.OpenEnd, ErrUnexpectedContent)
	}
}

func checkAngularAttribute(b *builder, written *Attribute) {
	name := written.Name
	if strings.HasPrefix(name, ":") || angularPrefix(name) != "" && angularLocalName(name) == "" {
		b.report(written.NameSpan.Start, written.NameSpan.End, ErrInvalidAttributeName)
	}
}

func checkAngularText(b *builder, at Span) {
	if inSwitch(b) && !isBlank(b.decode(at.Start, at.End, inText)) {
		b.report(at.Start, at.End, ErrUnexpectedContent)
	}
}

func inSwitch(b *builder) bool {
	top := b.stack.top()

	return top != nil && top.block != nil && top.block.Name == switchBlock &&
		!unchecked(b)
}

func unchecked(b *builder) bool {
	return b.isolated || b.inUndecoded()
}

func nonBindable(element *Element) bool {
	return containsAttribute(element.Attributes, angularNonBindable)
}

func readAttributeName(b *builder, start int) {
	depth := 0
	bracketed := start < len(b.source) && b.source[start] == '['

	for ; b.pos < len(b.source); b.pos++ {
		character := b.source[b.pos]

		if bracketed {
			depth += depthStep(character, '[', ']')
		}

		if depth > 0 && (character == '\n' || character == '\r') ||
			depth <= 0 && endsPlainName(b, start, character) {
			return
		}
	}
}

func endsPlainName(b *builder, start int, character byte) bool {
	switch {
	case b.tagSpace(b.pos) > 0 || strings.IndexByte(attributeNameStop, character) >= 0:
		return true
	case strings.IndexByte(attributeNameQuotes, character) < 0:
		return false
	case b.pos > start:
		return true
	default:
		b.report(b.pos, b.pos+1, ErrUnexpectedCharacterInAttributeName)

		return false
	}
}

func angularValue(b *builder, written *Attribute) {
	if quote := b.peek(0); quote == '"' || quote == '\'' {
		b.pos++
		start := b.pos
		lexAngularValue(b, func() bool {
			return b.peek(0) == quote
		})

		value := Span{start, b.pos}
		if b.pos < len(b.source) {
			b.pos++
		}

		b.settleLexedValue(written, value)

		return
	}

	start := b.pos
	if b.peek(0) == '>' || b.pos >= len(b.source) {
		written.ValueSpan = Span{start, start}

		b.report(b.pos, b.pos, ErrMissingAttributeValue)

		return
	}

	lexAngularValue(b, func() bool {
		return b.pos >= len(b.source) || b.tagSpace(b.pos) > 0 ||
			strings.IndexByte(angularNameEnd, b.peek(0)) >= 0
	})
	b.settleLexedValue(written, Span{start, b.pos})
}

func lexAngularValue(b *builder, done func() bool) {
	for b.pos < len(b.source) && !done() {
		if b.expressions.interpolation.Attributes &&
			strings.HasPrefix(b.source[b.pos:], b.expressions.interpolation.Open) {
			b.lexInterpolation(done)

			continue
		}

		b.pos++
	}
}

func angularRawEnd(b *builder, name string) int {
	if !strings.HasPrefix(b.source[b.pos:], "</") {
		return 0
	}

	local := angularLocalName(name)
	start := b.afterSpace(b.pos+len("</"), isAngularSpace)

	end := start + len(local)
	if end > len(b.source) || !asciiEqualFold(b.source[start:end], local) {
		return 0
	}

	end = b.afterSpace(end, isAngularSpace)
	if b.byteAt(end) != '>' {
		return 0
	}

	return end + len(">") - b.pos
}
