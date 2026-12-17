package forma

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	svelteMetaPrefix    = "svelte:"
	svelteHead          = "svelte:head"
	svelteElement       = "svelte:element"
	svelteAttach        = "@attach"
	awaitBlock          = "await"
	eachBlock           = "each"
	snippetBlock        = "snippet"
	thenBranch          = "then"
	catchBranch         = "catch"
	constTag            = "const"
	htmlTag             = "html"
	styleDirective      = "style"
	slotElement         = "slot"
	thisAttribute       = "this"
	shadowRootAttribute = "shadowrootmode"
	attributeKeyPrefix  = "attribute "
	moduleScriptKey     = "script module"
	reservedPunctuation = "^$@%&#?!|()[]{}*+~;"
)

var (
	svelteElementName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]*(?:-[a-zA-Z0-9.\-_` +
		`\x{B7}\x{C0}-\x{D6}\x{D8}-\x{F6}\x{F8}-\x{37D}\x{37F}-\x{1FFF}\x{200C}-\x{200D}` +
		`\x{203F}-\x{2040}\x{2070}-\x{218F}\x{2C00}-\x{2FEF}\x{3001}-\x{D7FF}\x{F900}-\x{FDCF}` +
		`\x{FDF0}-\x{FFFD}\x{10000}-\x{EFFFF}]*)?$`)
	svelteNamespacedName = regexp.MustCompile(
		`^[a-zA-Z][a-zA-Z0-9]*:[a-zA-Z][a-zA-Z0-9-]*[a-zA-Z0-9]$`,
	)
)

type svelteTraits uint8

const (
	specialElement svelteTraits = 1 << iota
	knownMeta
	rootOnly
	takesNoContent
	scopesPlacement
	holdsConst
	regularAttributes
)

type svelteRole int

const (
	regularRole svelteRole = iota
	transparentRole
	boundaryRole
)

// Svelte returns a new [Dialect] of a Svelte 5 component: exact names, JavaScript's whitespace
// between the parts of a tag, comments between attributes, {…} expressions and blocks, and the
// parse-phase rules of Svelte's compiler.
//
// Expressions are read in content, in attribute values, mixed with text as in class="a {b}", and
// as {name}, {...spread} and {@attach …} attributes; the code holds no markup. The blocks are
// {#if} with {:else if} and {:else}, {#each} with {:else}, {#await} with {:then} and {:catch},
// {#key}, {#snippet}, and the void {@html}, {@const}, {@render} and {@debug}. Script and style
// hold raw text and textarea holds text and expressions. Void, SVG and MathML elements,
// components and <svelte:…> elements close themselves. The tree is built as written, without
// browser repairs; instead, a start tag that Svelte lets close an open element reports
// implied-end, and an element placed where a browser would move it reports misplaced-element.
func Svelte() *Dialect {
	return &Dialect{
		Content:     svelteContent,
		Expressions: svelteExpressionSyntax(),
		Directives:  svelteDirectives(),
		TagComments: true,
		TagSpace:    jsscan.IsSpace,
		SelfClosing: svelteSelfClosing,
		ImpliedEnds: ImpliedEnds{Closes: svelteImpliedEnds()},
		Rendering:   svelteRendering,
		rules:       svelteRules(),
	}
}

func svelteRules() *presetRules {
	children := svelteChildren()

	return &presetRules{
		duplicateKey: svelteDuplicateKey,
		attribute:    checkSvelteAttribute,
		plainTag:     plainSvelteTag,
		startTag: func(b *builder, element *Element) {
			checkSvelteStartTag(b, element, children)
		},
		closed: checkSvelteContent,
		text: func(b *builder, at Span) {
			checkSvelteText(b, at, children)
		},
		rendering:    svelteContextRendering,
		blocks:       svelteBlockSyntax,
		exactRawEnd:  true,
		bareDoctype:  true,
		rejectsCDATA: true,
	}
}

func svelteExpressionSyntax() *expressionSyntax {
	return &expressionSyntax{
		opens: opensBrace,
		read: func(b *builder, _ readMode) *Expression {
			return svelteBraces(b, b.pos)
		},
		attribute: func(b *builder, written *Attribute) bool {
			if b.plainTag {
				return false
			}

			*written = svelteAttribute(b)

			return true
		},
		value: func(b *builder, written *Attribute) bool {
			if b.plainTag {
				return false
			}

			svelteValue(b, written)

			return true
		},
		quotedValues: true,
		attachments:  true,
	}
}

type childRule struct {
	direct     []string
	descendant []string
	resetBy    []string
	only       []string
}

func svelteImpliedEnds() map[string][]string {
	closes := map[string][]string{}
	for parent, rule := range svelteOmittedEnds() {
		closes[parent] = slices.Concat(rule.direct, rule.descendant)
	}

	return closes
}

func svelteOmittedEnds() map[string]childRule {
	cells := childRule{direct: []string{"td", "th", "tr"}}
	terms := childRule{descendant: []string{"dt", "dd"}, resetBy: []string{"dl"}}
	annotations := childRule{descendant: []string{"rt", "rp"}}

	return map[string]childRule{
		"li":            {direct: []string{"li"}},
		"dt":            terms,
		"dd":            terms,
		"p":             {descendant: append(paragraphClosers(), menuElement)},
		"rt":            annotations,
		"rp":            annotations,
		optgroupElement: {descendant: []string{optgroupElement}},
		optionElement:   {descendant: []string{optionElement, optgroupElement}},
		theadElement:    {direct: []string{tbodyElement, tfootElement}},
		tbodyElement:    {direct: []string{tbodyElement, tfootElement}},
		tfootElement:    {direct: []string{tbodyElement}},
		"tr":            {direct: []string{"tr", tbodyElement}},
		"td":            cells,
		"th":            cells,
	}
}

func svelteChildren() map[string]childRule {
	children := svelteOmittedEnds()
	headings := childRule{descendant: []string{"h1", "h2", "h3", "h4", "h5", "h6"}}
	rows := childRule{
		only: []string{"tr", styleElement, scriptElement, templateElement},
	}

	for _, name := range []string{formElement, "a", "button"} {
		children[name] = childRule{descendant: []string{name}}
	}

	for _, name := range headings.descendant {
		children[name] = headings
	}

	children["tr"] = childRule{
		only: []string{"th", "td", styleElement, scriptElement, templateElement},
	}
	children[tbodyElement] = rows
	children[theadElement] = rows
	children[tfootElement] = rows
	children[colgroupElement] = childRule{
		only: []string{colElement, templateElement},
	}
	children[tableElement] = childRule{only: []string{
		captionElement,
		colgroupElement,
		tbodyElement,
		theadElement,
		tfootElement,
		styleElement,
		scriptElement,
		templateElement,
	}}
	children[headElement] = childRule{only: []string{
		baseElement,
		basefontElement,
		bgsoundElement,
		linkElement,
		metaElement,
		titleElement,
		noscriptElement,
		noframesElement,
		styleElement,
		scriptElement,
		templateElement,
	}}
	children[documentElement] = childRule{
		only: []string{headElement, bodyElement, framesetElement},
	}
	children[framesetElement] = childRule{only: []string{frameElement}}

	return children
}

func svelteSelfClosing(tag Tag) bool {
	name := unprefixed(tag.Name)

	return tag.Rendering != RenderedAsWritten || isForeignName(name) ||
		svelteContent(Tag{Name: name}) == Void
}

func svelteContent(tag Tag) Content {
	switch tag.Name {
	case scriptElement, styleElement:
		return RawText
	case textareaElement:
		return EscapableRawText
	case "command", keygenElement, paramElement:
		return Void
	default:
		if isVoidElement(tag.Name) {
			return Void
		}

		return Normal
	}
}

func svelteTraitsOf(name string) svelteTraits {
	switch {
	case strings.HasPrefix(name, svelteMetaPrefix):
		return specialElement | svelteMetaTraits(name)
	case isSvelteComponent(name):
		return specialElement | scopesPlacement | holdsConst
	default:
		return 0
	}
}

func svelteMetaTraits(name string) svelteTraits {
	switch name {
	case svelteHead:
		return knownMeta | rootOnly
	case "svelte:options", "svelte:window", "svelte:document", "svelte:body":
		return knownMeta | rootOnly | takesNoContent
	case svelteElement:
		return knownMeta | scopesPlacement | regularAttributes
	case "svelte:component", "svelte:fragment":
		return knownMeta | scopesPlacement | holdsConst
	case "svelte:self":
		return knownMeta | scopesPlacement
	case "svelte:boundary":
		return knownMeta | holdsConst
	default:
		return 0
	}
}

func svelteRendering(tag Tag) Rendering {
	switch {
	case tag.Name == svelteHead:
		return RenderedElsewhere
	case tag.Name == slotElement || svelteTraitsOf(tag.Name)&specialElement != 0:
		return RenderedUnknown
	default:
		return RenderedAsWritten
	}
}

func svelteContextRendering(b *builder, name string, rendering Rendering) Rendering {
	switch {
	case name == slotElement && inShadowRoot(b):
		return RenderedAsWritten
	case name == slotElement, name == titleElement && inSvelteHead(b):
		return RenderedUnknown
	default:
		return rendering
	}
}

func svelteRoleOf(name string, rendering Rendering) svelteRole {
	traits := svelteTraitsOf(name)

	switch {
	case traits&scopesPlacement != 0:
		return boundaryRole
	case traits&specialElement != 0,
		(name == slotElement || name == titleElement) && rendering != RenderedAsWritten:
		return transparentRole
	default:
		return regularRole
	}
}

func frameRole(open *frame) svelteRole {
	return svelteRoleOf(open.element.Name, open.rendering)
}

func openingRole(b *builder, name string) svelteRole {
	return svelteRoleOf(name, svelteContextRendering(b, name, RenderedAsWritten))
}

func inSvelteHead(b *builder) bool {
	for _, open := range slices.Backward(b.stack) {
		if !open.holdsElement() {
			continue
		}

		switch name := open.element.Name; {
		case name == svelteHead,
			name == titleElement && open.rendering != RenderedAsWritten:
			return true
		case isSvelteComponent(name) || frameRole(open) == regularRole:
			return false
		default:
		}
	}

	return false
}

func inShadowRoot(parser *builder) bool {
	for _, open := range slices.Backward(parser.stack) {
		switch {
		case !open.holdsElement():
		case open.element.Name == slotElement:
			return open.rendering == RenderedAsWritten
		case declaresShadowRoot(parser, open.element.Attributes) && frameRole(open) == regularRole:
			return true
		default:
		}
	}

	return false
}

func declaresShadowRoot(parser *builder, attributes []Attribute) bool {
	for index := range attributes {
		written := &attributes[index]
		if written.Name == shadowRootAttribute {
			return true
		}

		if written.Name != "" || written.Expression == nil || written.Expression.Spread {
			continue
		}

		if parser.slice(
			parser.trimmed(written.Expression.Code, jsscan.IsSpace),
		) == shadowRootAttribute {
			return true
		}
	}

	return false
}

func isSvelteComponent(name string) bool {
	first, width := utf8.DecodeRuneInString(name)
	rest := name[width:]

	switch {
	case unicode.Is(unicode.Lu, first):
		return strings.IndexFunc(rest, func(character rune) bool {
			return character != '.' && !isComponentPart(character)
		}) < 0
	case !strings.Contains(rest, "."):
		return false
	default:
		return jsscan.IsIDStart(first) && dottedComponent(rest)
	}
}

func dottedComponent(rest string) bool {
	parts := 0

	for part := range strings.SplitSeq(rest, ".") {
		if parts > 0 && part == "" ||
			strings.IndexFunc(part, func(character rune) bool {
				return !isComponentPart(character)
			}) >= 0 {
			return false
		}

		parts++
	}

	return parts > 1
}

func isComponentPart(character rune) bool {
	return character == '$' || jsscan.IsIDContinue(character)
}

func svelteDirectives() []Directive {
	prefixes := []string{
		"on", "bind", "class", styleDirective, "use", "transition", "in", "out", "animate", "let",
	}
	directives := make([]Directive, 0, len(prefixes))

	for _, prefix := range prefixes {
		directives = append(directives, Directive{
			Prefix:          prefix + ":",
			Named:           true,
			NameEnd:         "|",
			ExpressionValue: prefix != styleDirective,
		})
	}

	return directives
}

func svelteBraces(parser *builder, open int) *Expression {
	sigil := svelteSigil(parser, open)
	if sigil < 0 {
		return parser.braces(open)
	}

	nameEnd := parser.scanWhile(sigil+1, len(parser.source), isAlpha)
	if parser.source[sigil] == '/' &&
		!strings.HasPrefix(strings.TrimLeftFunc(parser.source[nameEnd:], jsscan.IsSpace), "}") {
		return parser.braces(open)
	}

	parser.report(open, nameEnd, ErrMisplacedBlock)

	return parser.scanCode(open, nameEnd)
}

func svelteAttribute(parser *builder) Attribute {
	start := parser.pos
	inner := parser.afterSpace(start+len("{"), jsscan.IsSpace)

	if name := inner + len(svelteAttach); strings.HasPrefix(parser.source[inner:], svelteAttach) &&
		(name == len(parser.source) || !isAlphanumeric(parser.source[name])) {
		return attachment(parser, start, inner)
	}

	expression := parser.braces(start)
	if expression.Spread && !strings.HasPrefix(parser.source[inner:], "...") ||
		!expression.Spread && !shorthand(parser, expression.Code) {
		parser.report(expression.Start, expression.End, ErrInvalidAttributeShorthand)
	}

	return attributeOf(expression)
}

func attachment(b *builder, start, name int) Attribute {
	nameEnd := name + len(svelteAttach)
	expression := b.scanCode(start, nameEnd)

	if expression.Empty || b.spaceWidth(nameEnd, jsscan.IsSpace) == 0 {
		b.report(expression.Start, expression.End, ErrInvalidBlockTag)
	}

	return Attribute{
		Span:       expression.Span,
		Name:       svelteAttach,
		NameSpan:   Span{name, nameEnd},
		HasValue:   true,
		ValueSpan:  expression.Span,
		Expression: expression,
	}
}

func shorthand(b *builder, code Span) bool {
	written := b.trimmed(code, jsscan.IsSpace)
	s := b.codeScanner()
	s.Reset(written.Start)

	return s.Scan() == jsscan.Identifier && s.Start() == written.Start &&
		s.End() == written.End && plainIdentifier(s.Text())
}

func svelteValue(parser *builder, written *Attribute) {
	if quote := parser.peek(0); quote == '"' || quote == '\'' {
		quotedParts(parser, written, quote)

		return
	}

	start := parser.pos

	if strings.HasPrefix(parser.source[parser.pos:], "/>") {
		parser.pos++
		written.Value, written.ValueSpan = "/", Span{start, parser.pos}

		return
	}

	parts := valueParts(parser, unquotedValueStops, func() bool {
		return endsUnquoted(parser)
	})
	written.ValueSpan = Span{start, parser.pos}

	if len(parts) == 0 {
		parser.report(parser.pos, parser.pos, ErrMissingAttributeValue)

		return
	}

	if expression, ok := parts[0].(*Expression); ok && len(parts) == 1 {
		written.Expression = expression

		return
	}

	settleValue(written, parts)
}

func quotedParts(parser *builder, written *Attribute, quote byte) {
	parser.pos++
	start := parser.pos
	parts := valueParts(parser, "", func() bool {
		return parser.peek(0) == quote
	})
	written.ValueSpan = Span{start, parser.pos}

	if parser.pos < len(parser.source) {
		parser.pos++
	}

	settleValue(written, parts)
}

func endsUnquoted(b *builder) bool {
	return b.tagSpace(b.pos) > 0 || b.peek(0) == '>' || b.peek(0) == '/' && b.peek(1) == '>'
}

func valueParts(parser *builder, rejected string, done func() bool) []Node {
	var parts []Node

	text := parser.pos
	flush := func() {
		if parser.pos > text {
			parts = append(
				parts,
				&Text{
					Span: Span{text, parser.pos},
					Text: parser.decode(text, parser.pos, inAttribute),
				},
			)
		}
	}

	for parser.pos < len(parser.source) && !done() {
		if parser.peek(0) != '{' {
			if strings.IndexByte(rejected, parser.peek(0)) >= 0 {
				parser.report(
					parser.pos,
					parser.pos+1,
					ErrUnexpectedCharacterInUnquotedAttributeValue,
				)
			}

			parser.pos++

			continue
		}

		flush()

		parts = append(parts, svelteBraces(parser, parser.pos))
		text = parser.pos
	}

	flush()

	return parts
}

func svelteDuplicateKey(parser *builder, attribute *Attribute) string {
	name := attribute.Name

	switch {
	case name == "":
		return shorthandKey(parser, attribute)
	case name == svelteAttach || name == thisAttribute:
		return ""
	case parser.directiveOf(name) == nil:
		return attributeKeyPrefix + name
	default:
		return directiveKey(name)
	}
}

func shorthandKey(b *builder, attribute *Attribute) string {
	if attribute.Expression == nil || attribute.Expression.Spread {
		return ""
	}

	return attributeKeyPrefix + b.slice(b.trimmed(attribute.Expression.Code, jsscan.IsSpace))
}

func directiveKey(name string) string {
	prefix, rest, _ := strings.Cut(name, ":")
	name, _, _ = strings.Cut(rest, "|")

	switch {
	case name == thisAttribute:
		return ""
	case prefix == "bind":
		return attributeKeyPrefix + name
	case prefix == "class" || prefix == styleDirective:
		return prefix + " " + name
	default:
		return ""
	}
}

func plainSvelteTag(b *builder, name string) bool {
	return b.atRoot() && (name == scriptElement || name == styleElement)
}

func checkSvelteAttribute(parser *builder, written *Attribute, _ []Attribute) {
	if parser.plainTag || parser.directiveOf(written.Name) != nil {
		return
	}

	if len(written.Parts) > 1 && !quotedValue(parser, written) {
		parser.report(written.Start, written.End, ErrUnquotedAttributeSequence)
	}
}

func quotedValue(b *builder, written *Attribute) bool {
	start := written.ValueSpan.Start

	return start > 0 && (b.source[start-1] == '"' || b.source[start-1] == '\'')
}

func validSvelteAttributeName(name string) bool {
	return strings.IndexByte("0123456789-.", name[0]) < 0 &&
		!strings.ContainsAny(name, reservedPunctuation)
}

func checkSvelteStartTag(parser *builder, element *Element, children map[string]childRule) {
	role := openingRole(parser, element.Name)

	checkSvelteName(parser, element)
	checkAttributeNames(parser, element, role)
	checkSvelteUnique(parser, element)
	checkSveltePlacement(parser, element, role, children)
}

func checkSvelteName(parser *builder, element *Element) {
	name := element.Name

	if strings.HasPrefix(name, svelteMetaPrefix) && svelteTraitsOf(name)&knownMeta == 0 ||
		!svelteElementName.MatchString(name) && !svelteNamespacedName.MatchString(name) &&
			!isSvelteComponent(name) {
		parser.report(element.NameSpan.Start, element.NameSpan.End, ErrInvalidTagName)
	}
}

func checkAttributeNames(parser *builder, element *Element, role svelteRole) {
	name := element.Name

	if plainSvelteTag(parser, name) ||
		role != regularRole && svelteTraitsOf(name)&regularAttributes == 0 {
		return
	}

	for _, written := range element.Attributes {
		if written.Name == "" || written.Name == svelteAttach ||
			parser.directiveOf(written.Name) != nil ||
			validSvelteAttributeName(written.Name) {
			continue
		}

		parser.report(written.NameSpan.Start, written.NameSpan.End, ErrInvalidAttributeName)
	}
}

func checkSvelteUnique(parser *builder, element *Element) {
	key := uniqueKey(parser, element)
	if key == "" {
		return
	}

	if parser.seen == nil {
		parser.seen = map[string]bool{}
	}

	if parser.seen[key] {
		parser.report(element.Start, element.OpenEnd, ErrDuplicateElement)
	}

	parser.seen[key] = true
}

func uniqueKey(parser *builder, element *Element) string {
	name := element.Name

	switch {
	case svelteTraitsOf(name)&rootOnly != 0:
		return name
	case !parser.atRoot():
		return ""
	case name == scriptElement && (containsAttribute(element.Attributes, "module") ||
		containsAttribute(element.Attributes, "context")):
		return moduleScriptKey
	case name == scriptElement || name == styleElement:
		return name
	default:
		return ""
	}
}

func checkSveltePlacement(parser *builder,
	element *Element,
	role svelteRole,
	children map[string]childRule,
) {
	name := element.Name

	if svelteTraitsOf(name)&rootOnly != 0 && !parser.atRoot() {
		parser.report(element.Start, element.OpenEnd, ErrMisplacedElement)

		return
	}

	if role != regularRole {
		return
	}

	ancestors := svelteAncestors(parser)
	for index := range ancestors {
		if !validPlacement(name, ancestors[:index+1], children) {
			parser.report(element.Start, element.OpenEnd, ErrMisplacedElement)

			return
		}
	}
}

func svelteAncestors(b *builder) []string {
	var ancestors []string

	for _, open := range slices.Backward(b.stack) {
		switch {
		case open.block != nil:
			return ancestors
		case open.fragment:
			continue
		default:
		}

		switch frameRole(open) {
		case boundaryRole:
			return ancestors
		case regularRole:
			ancestors = append(ancestors, open.element.Name)
		case transparentRole:
		}
	}

	return ancestors
}

func checkSvelteText(parser *builder, span Span, children map[string]childRule) {
	if strings.Trim(parser.slice(span), " \t\r\n") == "" {
		return
	}

	parent := svelteParentElement(parser)
	if parent != "" && !validWithParent("#text", parent, children) {
		parser.report(span.Start, span.End, ErrMisplacedElement)
	}
}

func svelteParentElement(b *builder) string {
	for _, open := range slices.Backward(b.stack) {
		switch {
		case open.block != nil && open.block.Name == snippetBlock:
			return ""
		case !open.holdsElement():
			continue
		default:
		}

		switch frameRole(open) {
		case boundaryRole:
			return ""
		case regularRole:
			return open.element.Name
		case transparentRole:
		}
	}

	return ""
}

func validPlacement(child string, ancestors []string, children map[string]childRule) bool {
	if len(ancestors) == 1 {
		return validWithParent(child, ancestors[0], children)
	}

	if strings.Contains(child, "-") {
		return true
	}

	rule := children[ancestors[len(ancestors)-1]]
	if !slices.Contains(rule.descendant, child) {
		return true
	}

	return rule.resetBy != nil &&
		slices.ContainsFunc(ancestors[:len(ancestors)-1], func(between string) bool {
			return strings.Contains(between, "-") || slices.Contains(rule.resetBy, between)
		})
}

func validWithParent(child, parent string, children map[string]childRule) bool {
	if strings.Contains(child, "-") || strings.Contains(parent, "-") ||
		parent == templateElement {
		return true
	}

	rule := children[parent]

	switch {
	case slices.Contains(rule.direct, child), slices.Contains(rule.descendant, child):
		return false
	case rule.only != nil:
		return slices.Contains(rule.only, child)
	default:
		return !isTablePart(child) &&
			!oneOf(
				child,
				bodyElement,
				framesetElement,
				frameElement,
				headElement,
				documentElement,
			)
	}
}

func checkSvelteContent(parser *builder, element *Element) {
	if svelteTraitsOf(element.Name)&takesNoContent == 0 || len(element.Children) == 0 {
		return
	}

	first, last := element.Children[0].Bounds(), element.Children[len(element.Children)-1].Bounds()
	parser.report(first.Start, last.End, ErrUnexpectedContent)
}
