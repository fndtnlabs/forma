package forma

// Dialect describes how a markup language differs from HTML. The zero value is a strict, minimal
// dialect: case-sensitive names, normal content and an end tag or /> for every element, and no
// expressions, frontmatter, fragments or browser repairs.
//
// [HTML], [Vue], [Astro], [Svelte] and [Angular] return a new Dialect on every call; change its
// fields to customize it. A preset also reads the blocks of its language and checks the rules of
// its compiler that no field describes, such as Svelte's element placement, and a copy of it keeps
// them.
type Dialect struct {
	// Names is how element names are cased and matched.
	Names Names
	// Content gives each element its content model; nil gives every element [Normal] content. It
	// is also asked about each end tag, with no attributes, to find void elements.
	Content func(Tag) Content
	// Expressions is the expression syntax; nil reads no expressions.
	Expressions Expressions
	// Directives lists the kinds of attribute that a compiler reads as directives, whose names
	// and values are checked outside verbatim elements.
	Directives []Directive
	// Frontmatter reads a --- fenced block of JavaScript at the start of the source.
	Frontmatter bool
	// Fragments reads <> and </>.
	Fragments bool
	// TagComments reads // and /* */ comments between the name, type arguments and attributes of
	// a start tag into [Element.Comments].
	TagComments bool
	// TagSpace reports the characters that separate the name, attributes and values of a tag. It
	// is asked only about control characters, space and non-ASCII characters; nil means HTML's
	// tab, line feed, form feed, carriage return and space.
	TagSpace func(rune) bool
	// SelfClosing reports whether an element may close itself with />; nil lets every element.
	// It is not asked about void elements, which always may.
	SelfClosing func(Tag) bool
	// ImpliedEnds says which start tags close an open element without its end tag.
	ImpliedEnds ImpliedEnds
	// BrowserRepairs reports each place where a browser would restructure the markup; the tree
	// still spells the source. Its checks compare names ignoring ASCII case, whatever Names is.
	BrowserRepairs bool
	// Verbatim reports the elements whose content holds no expressions, blocks or directive
	// checks, such as Vue's v-pre; their attributes are read as usual.
	Verbatim func(Tag) bool
	// Rendering says where a compiler renders each element; nil renders every element as
	// written.
	Rendering func(Tag) Rendering

	rules presetRules
}

// Names is how a dialect treats the case of element names. Attribute names keep their case.
type Names int

const (
	// Exact keeps names as written and matches end tags to start tags exactly.
	Exact Names = iota
	// Preserve keeps names as written and matches end tags to start tags ignoring ASCII case.
	Preserve
	// Fold lowercases the ASCII letters of element names, restores the case of SVG names in SVG
	// content, and matches end tags and finds duplicate attributes ignoring ASCII case, as HTML
	// does.
	Fold
)

// Content is the content model of an element.
type Content int

const (
	// Normal content holds markup, character references and expressions.
	Normal Content = iota
	// Void elements have no content and no end tag.
	Void
	// RawText content is one run of text up to the matching end tag, without character
	// references.
	RawText
	// EscapableRawText content is text up to the matching end tag, with character references and
	// expressions.
	EscapableRawText
	// PlainText content is raw text that runs to the end of the source.
	PlainText
	// Opaque content is raw text in another language up to the matching end tag. The element
	// has no children.
	Opaque
)

// Tag describes a start tag, or an end tag for [Dialect.Content], to the functions of a
// [Dialect].
type Tag struct {
	// Name is the element name as [Element.Name] holds it.
	Name string
	// Attributes holds the attributes of a start tag.
	Attributes []Attribute
	// Root reports a tag outside every element, fragment, block and expression.
	Root bool
	// Verbatim reports a tag inside a verbatim element.
	Verbatim bool
	// Foreign reports an SVG or MathML element; the children of an HTML integration point, such
	// as foreignObject, are HTML elements. In [Angular], it reports an element in a namespace:
	// written with a prefix such as svg:, or inside svg or math and not below a foreignObject.
	Foreign bool
	// Rendering is where the element renders, as [Dialect.Rendering] and the preset give it. It
	// is [RenderedAsWritten] for [Dialect.Rendering] itself and for an end tag.
	Rendering Rendering
}

// Rendering is where a dialect's compiler renders an element.
type Rendering int

const (
	// RenderedAsWritten elements render where they are written, as HTML elements.
	RenderedAsWritten Rendering = iota
	// RenderedUnknown elements, such as components and slots, render output that is unknown
	// where they are written. They get no browser-repair checks.
	RenderedUnknown
	// RenderedElsewhere elements, such as Astro's processed styles, are moved out of where they
	// are written. They get no browser-repair checks, and neither their tags nor their text count
	// as document content, so they may come before a doctype or after </html>.
	RenderedElsewhere
)

// Expressions is the expression syntax of a dialect: an [Interpolation] or [JavaScript], as a
// value or a pointer, or the Expressions of a preset, such as Svelte().Expressions.
type Expressions interface {
	expressions()
}

// Interpolation is an expression between fixed delimiters, such as Vue's {{ }}. With only Open
// and Close set, interpolations are read in content, and each ends at the first Close or,
// reporting eof-in-expression, at the end of the source.
type Interpolation struct {
	// Open opens an interpolation; empty reads none.
	Open string
	// Close closes an interpolation; empty reads none.
	Close string
	// Attributes also reads interpolations in attribute values, mixed with text as in
	// title="Hi {{ name }}", into [Attribute.Parts]. One that the end of its value cuts short
	// reports missing-interpolation-end and is text.
	Attributes bool
	// Quotes lists the characters that open and close strings inside an interpolation, such as
	// ' " and `. Close inside a string does not end the interpolation, and a quote after a
	// backslash does not close the string. In content, a backslash also keeps the character
	// after it from starting Close.
	Quotes string
	// Comment opens a comment inside an interpolation, such as //, which runs to a later Close and
	// in which quotes open no string. In content, that Close starts at least one character after
	// the comment opener.
	Comment string
	// EndsAtTag ends an interpolation in content at a tag start, a < followed by a letter, /, !
	// or ?, and in escapable raw text, such as a textarea, at its end tag. One cut short reports
	// missing-interpolation-end, or eof-in-expression at the end of the source.
	EndsAtTag bool
	// Decoded finds interpolations in decoded text, as Angular's compiler does, so braces
	// written as character references open and close one; only references that end with a
	// semicolon are decoded there. In escapable raw text an interpolation does not cross a
	// reference, and the references inside one are checked. In an attribute value that holds an
	// interpolation, a reference without its semicolon is reported even before = or a letter or
	// digit. An interpolation that does not close is text.
	Decoded bool
}

// JavaScript is Astro's expression syntax: {…} in content and as attributes, {…} and template
// literal attribute values, spreads, and markup nested in the code. A } outside every expression
// is an error.
type JavaScript struct{}

func (Interpolation) expressions()     {}
func (JavaScript) expressions()        {}
func (*expressionSyntax) expressions() {}

// Directive is a kind of attribute that a compiler reads as a directive, known by the start of
// its name, such as Vue's v- or Svelte's on:. An attribute is of the first kind in
// [Dialect.Directives] whose Prefix starts its name.
type Directive struct {
	// Prefix starts the name of every attribute of the kind; empty makes every attribute one.
	Prefix string
	// Named requires a name after Prefix; without one, as in v- or on:|once, the attribute
	// reports missing-directive-name.
	Named bool
	// NameEnd lists the characters that end the name after Prefix, such as the : before a Vue
	// argument or the | before Svelte's modifiers.
	NameEnd string
	// DynamicArgument reads [ in an attribute name as the start of an argument in code, whose
	// quotes and < are not reported, as in v-bind:[a['b']]. A name with no ] after its last [, as
	// in v-bind:[key, reports missing-dynamic-argument-end.
	DynamicArgument bool
	// ExpressionValue requires a value to be one expression, as in on:click={go} or
	// on:click="{go}", or reports invalid-directive-value. It is checked only when
	// [Dialect.Expressions] reads expressions in quoted attribute values.
	ExpressionValue bool
}

// ImpliedEnds is how a compiler that lets end tags be left out reads them. A start tag listed in
// Closes under the name of the innermost open element, with no block or fragment open inside it,
// closes the element and reports implied-end, or implied-paragraph-end when it closes a p.
// Unlike [Dialect.BrowserRepairs], which only reports, ImpliedEnds shapes the tree; a start tag
// that both report is reported once. With HTMLNames, the names in Closes are lowercase HTML
// element names, which close only HTML elements and match ignoring ASCII case. The zero value
// closes no element.
type ImpliedEnds struct {
	Closes    map[string][]string
	HTMLNames bool
}

type presetRules struct {
	duplicateKey      func(b *builder, attribute *Attribute) string
	attribute         func(b *builder, written *Attribute)
	plainTag          func(b *builder, name string) bool
	startTag          func(b *builder, element *Element)
	surround          func(b *builder, opened *frame) surroundings
	closed            func(b *builder, element *Element)
	text              func(b *builder, at Span)
	namespaceOf       func(b *builder, written string) namespace
	rendering         func(b *builder, name string, rendering Rendering) Rendering
	attributeName     func(b *builder, start int)
	attributeValue    func(b *builder, written *Attribute)
	rawEnd            func(b *builder, name string) int
	undecodedWithin   func(element *Element) bool
	leadingLineBreak  func(name string) bool
	readsTextAfter    func(element *Element) bool
	blocks            func() *blockSyntax
	tagNameStop       string
	solidusSpace      bool
	tagTypeArguments  bool
	jsxNames          bool
	verbatimAttribute string
	entities          map[string]string
	exactRawEnd       bool
	bareDoctype       bool
	rejectsCDATA      bool
	strictReferences  bool
}

func (b *builder) duplicateKey(attribute *Attribute) string {
	switch {
	case b.rules.duplicateKey != nil:
		return b.rules.duplicateKey(b, attribute)
	case b.dialect.Names == Fold:
		return asciiLower(attribute.Name)
	default:
		return attribute.Name
	}
}

func (b *builder) checkPresetText(at Span) {
	if b.rules.text != nil {
		b.rules.text(b, at)
	}
}

func (b *builder) dropsLeadingLineBreak(name string) bool {
	if b.rules.leadingLineBreak == nil {
		return dropsLeadingLineBreak(name)
	}

	return b.rules.leadingLineBreak(name)
}

func (d *Dialect) content(tag *Tag) Content {
	if d.Content == nil {
		return Normal
	}

	return d.Content(*tag)
}

func (d *Dialect) verbatim(tag *Tag) bool {
	return d.Verbatim != nil && d.Verbatim(*tag)
}

func (d *Dialect) rendering(tag *Tag) Rendering {
	if d.Rendering == nil {
		return RenderedAsWritten
	}

	return d.Rendering(*tag)
}

func (b *builder) rendering(tag *Tag) Rendering {
	rendering := b.dialect.rendering(tag)
	if b.rules.rendering == nil {
		return rendering
	}

	return b.rules.rendering(b, tag.Name, rendering)
}
