package forma

import "iter"

// Span is the half-open range of byte offsets [Start, End) into the parsed source.
type Span struct {
	Start int
	End   int
}

// Bounds returns span, so every node that embeds a Span implements [Node].
func (span Span) Bounds() Span {
	return span
}

// Node is a node of the tree: *[Element], *[Block], *[Text], *[Expression], *[Comment],
// *[Doctype] or *[Frontmatter].
type Node interface {
	// Bounds returns the span of source the node covers.
	Bounds() Span
	node()
}

// Document is the result of [Parse].
type Document struct {
	// Source is the parsed source.
	Source string
	// Dialect is the dialect the source was read in.
	Dialect *Dialect
	// Roots holds the nodes at the top of the tree, in source order.
	Roots []Node
	// Errors holds the syntax errors, sorted by their start.
	Errors []Error
}

// Element is an element written with a start tag.
type Element struct {
	// Span runs from the start tag to the end of the end tag or, without one, to where the
	// element was closed: an end tag or block end tag around it, a start tag that the dialect's
	// compiler lets close it, or the end of the source.
	Span

	// Name is the element name as [Dialect.Names] gives it.
	Name string
	// NameSpan is the name as written.
	NameSpan Span
	// OpenEnd is the offset just past the start tag.
	OpenEnd int
	// SelfClosing reports a start tag that ends with />, void or not.
	SelfClosing bool
	// EndTag is the span of the end tag, or nil when the element is void, self-closing or closed
	// without one.
	EndTag *Span
	// Attributes holds the attributes of the start tag in source order.
	Attributes []Attribute
	// Comments holds the // and /* */ comments between the attributes, read with
	// [Dialect.TagComments].
	Comments []*Comment
	// Content is the content model that [Dialect.Content] gave the element.
	Content Content
	// Children holds the child nodes; an [Opaque] element has none.
	Children []Node
	// Parent is the element around this one, past fragments and blocks, or nil at the root. For
	// markup nested in an expression it is the element around the expression.
	Parent *Element
}

// Attribute is an attribute as written in a start tag.
type Attribute struct {
	// Span runs from the start of the name, or of a {…} attribute, to the end of the value, quotes
	// included.
	Span

	// Name is the attribute name. It is empty for a {…} attribute, except for Svelte's
	// {@attach …}, whose Name is @attach.
	Name string
	// NameSpan is the name as written.
	NameSpan Span
	// HasValue reports an attribute written with a value.
	HasValue bool
	// Value is the value with its character references decoded. It is empty when Expression or
	// Parts holds the value.
	Value string
	// ValueSpan is the value without its quotes, or the span of Expression.
	ValueSpan Span
	// Expression holds a {…} attribute or a value that is one expression, as in a={b}.
	Expression *Expression
	// Parts holds a value that interpolates expressions, such as Svelte's class="a {b}" or
	// Angular's title="a {{b}}", as *[Text] and *[Expression] nodes in source order.
	Parts []Node
}

// Expression is an interpolation, such as Vue's or Angular's {{ }}, or a JavaScript expression,
// in content or as an attribute. Empty, Spread, SoleElement and Markup describe JavaScript code
// only.
type Expression struct {
	// Span covers the expression with its delimiters, such as {{ a }} or {a}.
	Span

	// Code is the code between the delimiters. For a template literal value it is the whole
	// literal, and for Svelte's {@attach …} the code after @attach.
	Code Span
	// Empty reports code that holds no tokens.
	Empty bool
	// Spread reports code that starts with ....
	Spread bool
	// SoleElement reports code that is one nested element.
	SoleElement bool
	// Markup holds the span of each run of markup that the code nests directly, in source order,
	// such as an element from its start tag to its end, or a fragment from <> through </>. The
	// code outside the runs is JavaScript. It is nil when the code nests no markup.
	Markup []Span
	// Children holds the markup nested in the code; the children of a fragment take its place.
	Children []Node
}

// Block is a control-flow block, such as Svelte's {#if a}…{:else}…{/if} or Angular's
// @if (a) {…} @else {…}, or a void block tag, such as {@html a} or @let a = 1;. Blocks and
// elements nest: neither closes while the other is open inside it.
//
// An Angular ICU message, such as {count, plural, =0 {none} other {many}}, is a Block named by its
// type, plural here, with one branch whose Header is the switch value and whose children are its
// cases. Each case is a Block named by its value, such as =0, with one branch that holds the
// case's content.
type Block struct {
	// Span runs from the opening tag to the end of the last branch.
	Span

	// Name is the name of the opening tag, such as if.
	Name string
	// Void reports a block tag with no content and no end tag, such as {@html a}. A Svelte block
	// tag whose name the syntax does not define is void too.
	Void bool
	// Branches holds the branch that the opening tag starts, then each branch that a
	// continuation tag, such as {:else}, starts, in source order. A void block has one.
	Branches []Branch
}

// Branch is one branch of a [Block], from its tag to the end of its last child or of its end tag.
type Branch struct {
	// Span runs from the tag to the end of the end tag or, without one, of the last child.
	Span

	// Name is the name that the tag gives the branch, with spaces collapsed, such as if, else if
	// or then. The first branch has the name of the block.
	Name string
	// NameSpan is the name as written.
	NameSpan Span
	// Header is the code that the tag holds, without the spaces around it, such as the a > 1 of
	// {#if a > 1} or what the parentheses of Angular's @for hold. Without code it is the empty
	// span at the end of the name. It follows the name, except in an ICU message.
	Header Span
	// OpenEnd is the offset just past the tag.
	OpenEnd int
	// EndTag is the tag that ends the branch: in Svelte the {/if} that ends the last branch, in
	// Angular the } of each branch. It is nil when the next branch's tag ends the branch, in a
	// void block, and when the block is closed without one.
	EndTag *Span
	// Leading holds the *[Text] and *[Comment] nodes between the end of the branch before and
	// this branch's tag, such as the spaces and comment of Angular's } <!-- c --> @else. They lie
	// inside the block's span and outside both branches'.
	Leading []Node
	// Children holds the content of the branch.
	Children []Node
}

// Text is a run of text, whose Text holds it with character references decoded where its content
// decodes them. A CDATA section is a Text whose span covers the whole section.
type Text struct {
	Span

	Text string
}

// Comment is a comment, a bogus comment or an end tag without a name, or, in
// [Element.Comments], a // or /* */ comment between attributes.
type Comment struct {
	Span
}

// Doctype is a document type declaration.
type Doctype struct {
	Span
}

// Frontmatter is a fenced block of code at the start of the document. Code is the code inside the
// fences.
type Frontmatter struct {
	Span

	Code Span
}

// Error is a syntax error: its Code at its Span of the source.
type Error struct {
	Span

	Code ErrorCode
}

func (*Element) node()     {}
func (*Block) node()       {}
func (*Text) node()        {}
func (*Expression) node()  {}
func (*Comment) node()     {}
func (*Doctype) node()     {}
func (*Frontmatter) node() {}

// Elements yields every element of the document in source order, including the elements in
// blocks, in expressions and in attribute values.
func (document *Document) Elements() iter.Seq[*Element] {
	return func(yield func(*Element) bool) {
		yieldElements(document.Roots, yield)
	}
}

func yieldElements(nodes []Node, yield func(*Element) bool) bool {
	for _, node := range nodes {
		if !yieldNodeElements(node, yield) {
			return false
		}
	}

	return true
}

func yieldNodeElements(node Node, yield func(*Element) bool) bool {
	switch current := node.(type) {
	case *Element:
		return yieldElement(current, yield)
	case *Block:
		return yieldBranchElements(current, yield)
	case *Expression:
		return yieldElements(current.Children, yield)
	default:
		return true
	}
}

func yieldElement(element *Element, yield func(*Element) bool) bool {
	return yield(element) && yieldAttributeElements(element, yield) &&
		yieldElements(element.Children, yield)
}

func yieldBranchElements(block *Block, yield func(*Element) bool) bool {
	for index := range block.Branches {
		if !yieldElements(block.Branches[index].Children, yield) {
			return false
		}
	}

	return true
}

func yieldAttributeElements(element *Element, yield func(*Element) bool) bool {
	for _, attribute := range element.Attributes {
		if attribute.Expression != nil && !yieldElements(attribute.Expression.Children, yield) ||
			!yieldElements(attribute.Parts, yield) {
			return false
		}
	}

	return true
}
