package forma_test

import (
	"html"
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
	"github.com/fndtnlabs/forma/internal/jsscan"
)

type checker struct {
	t        testing.TB
	document *forma.Document
	elements []*forma.Element
}

func checkDocument(tb testing.TB, document *forma.Document) {
	tb.Helper()

	check := &checker{t: tb, document: document}
	whole := forma.Span{Start: 0, End: len(document.Source)}
	check.nodes(document.Roots, whole, nil)

	for _, found := range document.Errors {
		check.within("error "+string(found.Code), found.Span, whole)
	}

	if !slices.IsSortedFunc(document.Errors, func(left, right forma.Error) int {
		return left.Start - right.Start
	}) {
		tb.Errorf("errors are not sorted by start: %v", document.Errors)
	}

	check.reachable()

	iterated := slices.Collect(document.Elements())
	if !slices.Equal(iterated, check.elements) {
		tb.Errorf(
			"Elements yields %d elements, the tree holds %d",
			len(iterated),
			len(check.elements),
		)
	}

	if !slices.IsSortedFunc(iterated, func(left, right *forma.Element) int {
		return left.Start - right.Start
	}) {
		tb.Error("Elements does not yield elements in source order")
	}
}

func (c *checker) within(what string, span, outer forma.Span) bool {
	if span.Start < outer.Start || span.End > outer.End || span.Start > span.End {
		c.t.Errorf("%s span %v is outside %v", what, span, outer)

		return false
	}

	return true
}

func (c *checker) slice(span forma.Span) string {
	return c.document.Source[span.Start:span.End]
}

func (c *checker) nodes(nodes []forma.Node, outer forma.Span, parent *forma.Element) {
	previous := outer.Start

	for _, node := range nodes {
		span := node.Bounds()
		if !c.within("node", span, outer) {
			continue
		}

		if span.Start < previous {
			c.t.Errorf(
				"node %v overlaps or precedes its previous sibling ending at %d",
				span,
				previous,
			)
		}

		previous = span.End

		c.node(node, parent)
	}
}

func (c *checker) node(node forma.Node, parent *forma.Element) {
	switch current := node.(type) {
	case *forma.Element:
		c.element(current, parent)
	case *forma.Block:
		c.block(current, parent)
	case *forma.Text:
		c.text(current)
	case *forma.Expression:
		c.expression(current, parent)
	case *forma.Comment:
		c.prefixed("comment", current.Span, "<")
	case *forma.Doctype:
		c.prefixed("doctype", current.Span, "<!")
	case *forma.Frontmatter:
		c.prefixed("frontmatter", current.Span, "---")
		c.within("frontmatter code", current.Code, current.Span)
	default:
		c.t.Errorf("unknown node %T", node)
	}
}

func (c *checker) block(block *forma.Block, parent *forma.Element) {
	branches := block.Branches
	if len(branches) == 0 || branches[0].Start != block.Start ||
		branches[len(branches)-1].End != block.End {
		c.t.Errorf("block %s at %d does not run from its first branch to its last", block.Name,
			block.Start)

		return
	}

	if block.Void && (len(branches) != 1 || len(branches[0].Children) > 0 ||
		branches[0].EndTag != nil || branches[0].OpenEnd != block.End) {
		c.t.Errorf("void block %s at %d has content", block.Name, block.Start)
	}

	if branches[0].Name != block.Name {
		c.t.Errorf("block %s opens with branch %s", block.Name, branches[0].Name)
	}

	c.branches(block, parent)
}

func (c *checker) branches(block *forma.Block, parent *forma.Element) {
	previous := block.Start

	for index := range block.Branches {
		branch := &block.Branches[index]
		if !c.within("branch", branch.Span, block.Span) {
			continue
		}

		if branch.Start < previous {
			c.t.Errorf("branch %s at %d overlaps the one before it", branch.Name, branch.Start)
		}

		c.leading(branch, forma.Span{Start: previous, End: branch.Start}, parent)

		previous = branch.End

		c.branch(branch, parent)
	}
}

func (c *checker) leading(branch *forma.Branch, gap forma.Span, parent *forma.Element) {
	for _, node := range branch.Leading {
		switch node.(type) {
		case *forma.Text, *forma.Comment:
		default:
			c.t.Errorf("branch %s at %d leads with %T", branch.Name, branch.Start, node)
		}
	}

	c.nodes(branch.Leading, gap, parent)
}

func (c *checker) branch(branch *forma.Branch, parent *forma.Element) {
	opening := forma.Span{Start: branch.Start, End: branch.OpenEnd}
	if !c.within("branch tag", opening, branch.Span) ||
		!c.within("branch name", branch.NameSpan, opening) ||
		!c.within("branch header", branch.Header, opening) {
		return
	}

	if branch.Header.Start < branch.NameSpan.End && branch.NameSpan.Start < branch.Header.End {
		c.t.Errorf("header %v of branch %s overlaps its name", branch.Header, branch.Name)
	}

	written := strings.Join(strings.Fields(c.slice(branch.NameSpan)), " ")
	if written != branch.Name {
		c.t.Errorf("branch %s is written %q", branch.Name, written)
	}

	content := forma.Span{Start: branch.OpenEnd, End: branch.End}

	if branch.EndTag != nil {
		if !c.within("block end tag", *branch.EndTag, content) ||
			branch.EndTag.End != branch.End {
			c.t.Errorf("end tag %v of branch %s is not at its end", *branch.EndTag, branch.Name)

			return
		}

		content.End = branch.EndTag.Start
	}

	c.nodes(branch.Children, content, parent)
}

func (c *checker) prefixed(what string, span forma.Span, prefix string) {
	if !strings.HasPrefix(c.slice(span), prefix) {
		c.t.Errorf("%s %q does not start with %q", what, c.slice(span), prefix)
	}
}

func (c *checker) text(text *forma.Text) {
	written := c.slice(text.Span)
	if text.Start == text.End {
		c.t.Errorf("empty text node at %d", text.Start)
	}

	if !strings.Contains(written, "&") && !strings.Contains(written, "<![CDATA[") &&
		written != text.Text {
		c.t.Errorf("text %q does not match its source %q", text.Text, written)
	}
}

func (c *checker) element(element, parent *forma.Element) {
	c.elements = append(c.elements, element)

	if element.Parent != parent {
		c.t.Errorf("element %s at %d has the wrong parent", element.Name, element.Start)
	}

	if !c.startTag(element) {
		return
	}

	if element.EndTag != nil {
		c.endTag(element)
	}

	c.attributes(element)

	c.selfClosing(element)

	if element.Content == forma.Opaque && len(element.Children) > 0 {
		c.t.Errorf("opaque element %s has children", element.Name)
	}

	content := forma.Span{Start: element.OpenEnd, End: element.End}
	if element.EndTag != nil {
		content.End = element.EndTag.Start
	}

	c.nodes(element.Children, content, element)
}

func (c *checker) selfClosing(element *forma.Element) {
	opening := c.slice(forma.Span{Start: element.Start, End: element.OpenEnd})
	ends := endsWithSolidus(strings.TrimSuffix(opening, ">"))

	if element.SelfClosing && !ends || !element.SelfClosing && c.closesItself(element) {
		c.t.Errorf("element %s at %d has SelfClosing %t", element.Name, element.Start,
			element.SelfClosing)
	}
}

func endsWithSolidus(opening string) bool {
	for index := range len(opening) {
		if opening[index] == '/' && triviaEnd(opening[index+1:]) == len(opening)-index-1 {
			return true
		}
	}

	return false
}

func triviaEnd(text string) int {
	return jsscan.New(text).TriviaEnd(0)
}

func (c *checker) closesItself(element *forma.Element) bool {
	opening := c.slice(forma.Span{Start: element.Start, End: element.OpenEnd})
	if !strings.HasSuffix(opening, "/>") {
		return false
	}

	slash := element.OpenEnd - len("/>")
	holds := func(span forma.Span) bool {
		return span.Start <= slash && slash < span.End
	}

	for _, attribute := range element.Attributes {
		if holds(attribute.Span) {
			return false
		}
	}

	return !slices.ContainsFunc(element.Comments, func(comment *forma.Comment) bool {
		return holds(comment.Span)
	})
}

func (c *checker) startTag(element *forma.Element) bool {
	opening := forma.Span{Start: element.Start, End: element.OpenEnd}
	if !c.within("element name", element.NameSpan, element.Span) ||
		!c.within("start tag", opening, element.Span) {
		return false
	}

	written := c.slice(element.NameSpan)
	named := written == element.Name || strings.EqualFold(written, element.Name)

	if triviaEnd(c.document.Source[element.Start+1:]) < element.NameSpan.Start-element.Start-1 ||
		c.document.Source[element.Start] != '<' ||
		!named {
		c.t.Errorf("element %s does not start with <%s", element.Name, written)
	}

	return true
}

func (c *checker) attributes(element *forma.Element) {
	opening := forma.Span{Start: element.NameSpan.End, End: element.OpenEnd}
	spans := make([]forma.Span, 0, len(element.Attributes)+len(element.Comments))

	for _, attribute := range element.Attributes {
		c.attribute(&attribute, opening, element)
		spans = append(spans, attribute.Span)
	}

	for _, comment := range element.Comments {
		written := c.slice(comment.Span)
		if c.within("tag comment", comment.Span, opening) &&
			!strings.HasPrefix(written, "//") && !strings.HasPrefix(written, "/*") {
			c.t.Errorf("tag comment %q does not start with // or /*", written)
		}

		spans = append(spans, comment.Span)
	}

	slices.SortStableFunc(spans, func(left, right forma.Span) int {
		return left.Start - right.Start
	})

	for index := 1; index < len(spans); index++ {
		if spans[index].Start < spans[index-1].End {
			c.t.Errorf("attribute or comment %v overlaps the one before it", spans[index])
		}
	}
}

func (c *checker) endTag(element *forma.Element) {
	if !c.within("end tag", *element.EndTag, element.Span) {
		return
	}

	if element.EndTag.End != element.End || element.EndTag.Start < element.OpenEnd {
		c.t.Errorf(
			"end tag %v of %s is not at the element's end",
			*element.EndTag,
			element.Name,
		)
	}

	c.prefixed("end tag", *element.EndTag, "</")
}

func (c *checker) attribute(
	attribute *forma.Attribute,
	opening forma.Span,
	owner *forma.Element,
) {
	if !c.within("attribute", attribute.Span, opening) ||
		!c.within("attribute name", attribute.NameSpan, attribute.Span) ||
		!c.within("attribute value", attribute.ValueSpan, attribute.Span) {
		return
	}

	if c.slice(attribute.NameSpan) != attribute.Name ||
		attribute.NameSpan.Start != attribute.Start && attribute.Expression == nil {
		c.t.Errorf(
			"attribute %q does not match its name %q",
			attribute.Name,
			c.slice(attribute.NameSpan),
		)
	}

	c.attributeValue(attribute, owner)
}

func (c *checker) attributeValue(attribute *forma.Attribute, owner *forma.Element) {
	if attribute.Expression != nil {
		if attribute.ValueSpan != attribute.Expression.Span {
			c.t.Errorf(
				"attribute %q has a value span apart from its expression",
				attribute.Name,
			)
		}

		c.expression(attribute.Expression, owner)

		return
	}

	if attribute.Parts != nil {
		if attribute.Value != "" {
			c.t.Errorf("attribute %q has both parts and a value", attribute.Name)
		}

		c.nodes(attribute.Parts, attribute.ValueSpan, owner)

		return
	}

	value := c.slice(attribute.ValueSpan)
	if !strings.Contains(value, "&") && value != attribute.Value {
		c.t.Errorf("attribute value %q does not match its source %q", attribute.Value, value)
	}
}

func (c *checker) expression(expression *forma.Expression, parent *forma.Element) {
	if !c.within("expression code", expression.Code, expression.Span) {
		return
	}

	written := c.slice(expression.Span)

	opener, ok := c.document.Dialect.Expressions.(forma.Interpolation)
	if ok && !strings.HasPrefix(written, opener.Open) &&
		(!opener.Decoded || !strings.HasPrefix(html.UnescapeString(written), opener.Open)) ||
		!ok && !strings.HasPrefix(written, "{") && !strings.HasPrefix(written, "`") {
		c.t.Errorf("expression %q opens with no delimiter", written)
	}

	c.markup(expression)
	c.nodes(expression.Children, expression.Code, parent)
}

func (c *checker) markup(expression *forma.Expression) {
	previous := expression.Code.Start

	for _, run := range expression.Markup {
		if run.Start < previous || !c.within("markup run", run, expression.Code) {
			c.t.Errorf("markup run %v overlaps the one before or leaves the code", run)

			return
		}

		c.run(expression, run)
		previous = run.End
	}

	for _, child := range expression.Children {
		element, ok := child.(*forma.Element)
		if ok && !slices.ContainsFunc(expression.Markup, func(run forma.Span) bool {
			return run.Start <= element.Start && element.End <= run.End
		}) {
			c.t.Errorf("nested element %s at %d lies in no markup run", element.Name,
				element.Start)
		}
	}
}

func (c *checker) run(expression *forma.Expression, run forma.Span) {
	inside := nodesWithin(expression.Children, run)

	opened := c.slice(run)[1:]
	if strings.HasPrefix(opened[triviaEnd(opened):], ">") {
		if len(inside) > 0 && inside[len(inside)-1].Bounds().End > run.End {
			c.t.Errorf("fragment run %v ends before its last node", run)
		}

		return
	}

	if len(inside) != 1 || inside[0].Bounds() != run {
		c.t.Errorf("markup run %v is not the span of one element", run)

		return
	}

	if _, ok := inside[0].(*forma.Element); !ok {
		c.t.Errorf("markup run %v holds no element", run)
	}
}

func nodesWithin(nodes []forma.Node, outer forma.Span) []forma.Node {
	inside := []forma.Node{}

	for _, node := range nodes {
		if bounds := node.Bounds(); outer.Start <= bounds.Start && bounds.End <= outer.End {
			inside = append(inside, node)
		}
	}

	return inside
}

func (c *checker) reachable() {
	if len(c.document.Errors) > 0 {
		return
	}

	source := c.document.Source
	covered := make([]bool, len(source))
	mark := func(span forma.Span) {
		for offset := span.Start; offset < span.End && offset < len(source); offset++ {
			covered[offset] = true
		}
	}

	markNodes(c.document.Roots, mark)

	for offset := len(source) - len(strings.TrimPrefix(source, "\uFEFF")); offset < len(source); {
		if covered[offset] {
			offset++

			continue
		}

		width := c.unreachableWidth(source[offset:])
		if width == 0 {
			c.t.Errorf("byte %d %q is in no node", offset, source[offset])

			return
		}

		offset += width
	}
}

func (c *checker) unreachableWidth(rest string) int {
	fragments := []string{"</>", "<>"}
	if !c.document.Dialect.Fragments {
		fragments = nil
	}

	for _, prefix := range append(fragments, " ", "\t", "\n", "\v", "\f", "\r", "\u00a0") {
		if strings.HasPrefix(rest, prefix) {
			return len(prefix)
		}
	}

	if tagSpace := c.document.Dialect.TagSpace; tagSpace != nil && '\t' <= rest[0] &&
		rest[0] <= ' ' && tagSpace(rune(rest[0])) {
		return 1
	}

	return 0
}

func markNodes(nodes []forma.Node, mark func(forma.Span)) {
	for _, node := range nodes {
		switch current := node.(type) {
		case *forma.Element:
			markElement(current, mark)
		case *forma.Block:
			markBranches(current, mark)
		default:
			mark(node.Bounds())
		}
	}
}

func markElement(element *forma.Element, mark func(forma.Span)) {
	mark(forma.Span{Start: element.Start, End: element.OpenEnd})

	if element.EndTag != nil {
		mark(*element.EndTag)
	}

	if element.Content == forma.Opaque {
		mark(forma.Span{Start: element.OpenEnd, End: element.End})
	}

	markNodes(element.Children, mark)
}

func markBranches(block *forma.Block, mark func(forma.Span)) {
	for index := range block.Branches {
		branch := &block.Branches[index]
		markNodes(branch.Leading, mark)
		mark(forma.Span{Start: branch.Start, End: branch.OpenEnd})

		if branch.EndTag != nil {
			mark(*branch.EndTag)
		}

		markNodes(branch.Children, mark)
	}
}
