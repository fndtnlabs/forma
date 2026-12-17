package forma_test

import (
	"html"
	"slices"
	"strings"
	"testing"

	"github.com/fndtnlabs/forma"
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

func (check *checker) within(what string, span, outer forma.Span) bool {
	if span.Start < outer.Start || span.End > outer.End || span.Start > span.End {
		check.t.Errorf("%s span %v is outside %v", what, span, outer)

		return false
	}

	return true
}

func (check *checker) slice(span forma.Span) string {
	return check.document.Source[span.Start:span.End]
}

func (check *checker) nodes(nodes []forma.Node, outer forma.Span, parent *forma.Element) {
	previous := outer.Start

	for _, node := range nodes {
		span := node.Bounds()
		if !check.within("node", span, outer) {
			continue
		}

		if span.Start < previous {
			check.t.Errorf(
				"node %v overlaps or precedes its previous sibling ending at %d",
				span,
				previous,
			)
		}

		previous = span.End

		check.node(node, parent)
	}
}

func (check *checker) node(node forma.Node, parent *forma.Element) {
	switch current := node.(type) {
	case *forma.Element:
		check.element(current, parent)
	case *forma.Block:
		check.block(current, parent)
	case *forma.Text:
		check.text(current)
	case *forma.Expression:
		check.expression(current, parent)
	case *forma.Comment:
		check.prefixed("comment", current.Span, "<")
	case *forma.Doctype:
		check.prefixed("doctype", current.Span, "<!")
	case *forma.Frontmatter:
		check.prefixed("frontmatter", current.Span, "---")
		check.within("frontmatter code", current.Code, current.Span)
	default:
		check.t.Errorf("unknown node %T", node)
	}
}

func (check *checker) block(block *forma.Block, parent *forma.Element) {
	branches := block.Branches
	if len(branches) == 0 || branches[0].Start != block.Start ||
		branches[len(branches)-1].End != block.End {
		check.t.Errorf("block %s at %d does not run from its first branch to its last", block.Name,
			block.Start)

		return
	}

	if block.Void && (len(branches) != 1 || len(branches[0].Children) > 0 ||
		branches[0].EndTag != nil || branches[0].OpenEnd != block.End) {
		check.t.Errorf("void block %s at %d has content", block.Name, block.Start)
	}

	if branches[0].Name != block.Name {
		check.t.Errorf("block %s opens with branch %s", block.Name, branches[0].Name)
	}

	check.branches(block, parent)
}

func (check *checker) branches(block *forma.Block, parent *forma.Element) {
	previous := block.Start

	for index := range block.Branches {
		branch := &block.Branches[index]
		if !check.within("branch", branch.Span, block.Span) {
			continue
		}

		if branch.Start < previous {
			check.t.Errorf("branch %s at %d overlaps the one before it", branch.Name, branch.Start)
		}

		check.leading(branch, forma.Span{Start: previous, End: branch.Start}, parent)

		previous = branch.End

		check.branch(branch, parent)
	}
}

func (check *checker) leading(branch *forma.Branch, gap forma.Span, parent *forma.Element) {
	for _, node := range branch.Leading {
		switch node.(type) {
		case *forma.Text, *forma.Comment:
		default:
			check.t.Errorf("branch %s at %d leads with %T", branch.Name, branch.Start, node)
		}
	}

	check.nodes(branch.Leading, gap, parent)
}

func (check *checker) branch(branch *forma.Branch, parent *forma.Element) {
	opening := forma.Span{Start: branch.Start, End: branch.OpenEnd}
	if !check.within("branch tag", opening, branch.Span) ||
		!check.within("branch name", branch.NameSpan, opening) ||
		!check.within("branch header", branch.Header, opening) {
		return
	}

	if branch.Header.Start < branch.NameSpan.End && branch.NameSpan.Start < branch.Header.End {
		check.t.Errorf("header %v of branch %s overlaps its name", branch.Header, branch.Name)
	}

	written := strings.Join(strings.Fields(check.slice(branch.NameSpan)), " ")
	if written != branch.Name {
		check.t.Errorf("branch %s is written %q", branch.Name, written)
	}

	content := forma.Span{Start: branch.OpenEnd, End: branch.End}

	if branch.EndTag != nil {
		if !check.within("block end tag", *branch.EndTag, content) ||
			branch.EndTag.End != branch.End {
			check.t.Errorf("end tag %v of branch %s is not at its end", *branch.EndTag, branch.Name)

			return
		}

		content.End = branch.EndTag.Start
	}

	check.nodes(branch.Children, content, parent)
}

func (check *checker) prefixed(what string, span forma.Span, prefix string) {
	if !strings.HasPrefix(check.slice(span), prefix) {
		check.t.Errorf("%s %q does not start with %q", what, check.slice(span), prefix)
	}
}

func (check *checker) text(text *forma.Text) {
	written := check.slice(text.Span)
	if text.Start == text.End {
		check.t.Errorf("empty text node at %d", text.Start)
	}

	if !strings.Contains(written, "&") && !strings.Contains(written, "<![CDATA[") &&
		written != text.Text {
		check.t.Errorf("text %q does not match its source %q", text.Text, written)
	}
}

func (check *checker) element(element, parent *forma.Element) {
	check.elements = append(check.elements, element)

	if element.Parent != parent {
		check.t.Errorf("element %s at %d has the wrong parent", element.Name, element.Start)
	}

	if !check.startTag(element) {
		return
	}

	if element.EndTag != nil {
		check.endTag(element)
	}

	check.attributes(element)

	check.selfClosing(element)

	if element.Content == forma.Opaque && len(element.Children) > 0 {
		check.t.Errorf("opaque element %s has children", element.Name)
	}

	content := forma.Span{Start: element.OpenEnd, End: element.End}
	if element.EndTag != nil {
		content.End = element.EndTag.Start
	}

	check.nodes(element.Children, content, element)
}

func (check *checker) selfClosing(element *forma.Element) {
	opening := check.slice(forma.Span{Start: element.Start, End: element.OpenEnd})
	ends := strings.HasSuffix(strings.TrimRight(strings.TrimSuffix(opening, ">"), " \t\n\f\r"), "/")

	if element.SelfClosing && !ends || !element.SelfClosing && check.closesItself(element) {
		check.t.Errorf("element %s at %d has SelfClosing %t", element.Name, element.Start,
			element.SelfClosing)
	}
}

func (check *checker) closesItself(element *forma.Element) bool {
	opening := check.slice(forma.Span{Start: element.Start, End: element.OpenEnd})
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

func (check *checker) startTag(element *forma.Element) bool {
	opening := forma.Span{Start: element.Start, End: element.OpenEnd}
	if !check.within("element name", element.NameSpan, element.Span) ||
		!check.within("start tag", opening, element.Span) {
		return false
	}

	written := check.slice(element.NameSpan)
	named := written == element.Name || strings.EqualFold(written, element.Name)

	if strings.TrimSpace(check.document.Source[element.Start+1:element.NameSpan.Start]) != "" ||
		check.document.Source[element.Start] != '<' ||
		!named {
		check.t.Errorf("element %s does not start with <%s", element.Name, written)
	}

	return true
}

func (check *checker) attributes(element *forma.Element) {
	opening := forma.Span{Start: element.NameSpan.End, End: element.OpenEnd}
	spans := make([]forma.Span, 0, len(element.Attributes)+len(element.Comments))

	for _, attribute := range element.Attributes {
		check.attribute(&attribute, opening, element)
		spans = append(spans, attribute.Span)
	}

	for _, comment := range element.Comments {
		written := check.slice(comment.Span)
		if check.within("tag comment", comment.Span, opening) &&
			!strings.HasPrefix(written, "//") && !strings.HasPrefix(written, "/*") {
			check.t.Errorf("tag comment %q does not start with // or /*", written)
		}

		spans = append(spans, comment.Span)
	}

	slices.SortStableFunc(spans, func(left, right forma.Span) int {
		return left.Start - right.Start
	})

	for index := 1; index < len(spans); index++ {
		if spans[index].Start < spans[index-1].End {
			check.t.Errorf("attribute or comment %v overlaps the one before it", spans[index])
		}
	}
}

func (check *checker) endTag(element *forma.Element) {
	if !check.within("end tag", *element.EndTag, element.Span) {
		return
	}

	if element.EndTag.End != element.End || element.EndTag.Start < element.OpenEnd {
		check.t.Errorf(
			"end tag %v of %s is not at the element's end",
			*element.EndTag,
			element.Name,
		)
	}

	check.prefixed("end tag", *element.EndTag, "</")
}

func (check *checker) attribute(
	attribute *forma.Attribute,
	opening forma.Span,
	owner *forma.Element,
) {
	if !check.within("attribute", attribute.Span, opening) ||
		!check.within("attribute name", attribute.NameSpan, attribute.Span) ||
		!check.within("attribute value", attribute.ValueSpan, attribute.Span) {
		return
	}

	if check.slice(attribute.NameSpan) != attribute.Name ||
		attribute.NameSpan.Start != attribute.Start && attribute.Expression == nil {
		check.t.Errorf(
			"attribute %q does not match its name %q",
			attribute.Name,
			check.slice(attribute.NameSpan),
		)
	}

	check.attributeValue(attribute, owner)
}

func (check *checker) attributeValue(attribute *forma.Attribute, owner *forma.Element) {
	if attribute.Expression != nil {
		if attribute.ValueSpan != attribute.Expression.Span {
			check.t.Errorf(
				"attribute %q has a value span apart from its expression",
				attribute.Name,
			)
		}

		check.expression(attribute.Expression, owner)

		return
	}

	if attribute.Parts != nil {
		if attribute.Value != "" {
			check.t.Errorf("attribute %q has both parts and a value", attribute.Name)
		}

		check.nodes(attribute.Parts, attribute.ValueSpan, owner)

		return
	}

	value := check.slice(attribute.ValueSpan)
	if !strings.Contains(value, "&") && value != attribute.Value {
		check.t.Errorf("attribute value %q does not match its source %q", attribute.Value, value)
	}
}

func (check *checker) expression(expression *forma.Expression, parent *forma.Element) {
	if !check.within("expression code", expression.Code, expression.Span) {
		return
	}

	written := check.slice(expression.Span)

	opener, ok := check.document.Dialect.Expressions.(forma.Interpolation)
	if ok && !strings.HasPrefix(written, opener.Open) &&
		(!opener.Decoded || !strings.HasPrefix(html.UnescapeString(written), opener.Open)) ||
		!ok && !strings.HasPrefix(written, "{") && !strings.HasPrefix(written, "`") {
		check.t.Errorf("expression %q opens with no delimiter", written)
	}

	check.markup(expression)
	check.nodes(expression.Children, expression.Code, parent)
}

func (check *checker) markup(expression *forma.Expression) {
	previous := expression.Code.Start

	for _, run := range expression.Markup {
		if run.Start < previous || !check.within("markup run", run, expression.Code) {
			check.t.Errorf("markup run %v overlaps the one before or leaves the code", run)

			return
		}

		check.run(expression, run)
		previous = run.End
	}

	for _, child := range expression.Children {
		element, ok := child.(*forma.Element)
		if ok && !slices.ContainsFunc(expression.Markup, func(run forma.Span) bool {
			return run.Start <= element.Start && element.End <= run.End
		}) {
			check.t.Errorf("nested element %s at %d lies in no markup run", element.Name,
				element.Start)
		}
	}
}

func (check *checker) run(expression *forma.Expression, run forma.Span) {
	inside := nodesWithin(expression.Children, run)

	if strings.HasPrefix(strings.TrimLeft(check.slice(run)[1:], " \t\n\f\r"), ">") {
		if len(inside) > 0 && inside[len(inside)-1].Bounds().End > run.End {
			check.t.Errorf("fragment run %v ends before its last node", run)
		}

		return
	}

	if len(inside) != 1 || inside[0].Bounds() != run {
		check.t.Errorf("markup run %v is not the span of one element", run)

		return
	}

	if _, ok := inside[0].(*forma.Element); !ok {
		check.t.Errorf("markup run %v holds no element", run)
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

func (check *checker) reachable() {
	if len(check.document.Errors) > 0 {
		return
	}

	source := check.document.Source
	covered := make([]bool, len(source))
	mark := func(span forma.Span) {
		for offset := span.Start; offset < span.End && offset < len(source); offset++ {
			covered[offset] = true
		}
	}

	markNodes(check.document.Roots, mark)

	for offset := len(source) - len(strings.TrimPrefix(source, "\uFEFF")); offset < len(source); {
		if covered[offset] {
			offset++

			continue
		}

		width := check.unreachableWidth(source[offset:])
		if width == 0 {
			check.t.Errorf("byte %d %q is in no node", offset, source[offset])

			return
		}

		offset += width
	}
}

func (check *checker) unreachableWidth(rest string) int {
	fragments := []string{"</>", "<>"}
	if !check.document.Dialect.Fragments {
		fragments = nil
	}

	for _, prefix := range append(fragments, " ", "\t", "\n", "\v", "\f", "\r", "\u00a0") {
		if strings.HasPrefix(rest, prefix) {
			return len(prefix)
		}
	}

	if tagSpace := check.document.Dialect.TagSpace; tagSpace != nil && '\t' <= rest[0] &&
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
