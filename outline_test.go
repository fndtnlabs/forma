package forma_test

import (
	"fmt"
	"strings"

	"github.com/fndtnlabs/forma"
)

func outline(document *forma.Document) string {
	var result strings.Builder

	writeNodes(&result, document.Source, document.Roots, 0)

	return result.String()
}

func writeNodes(result *strings.Builder, source string, nodes []forma.Node, depth int) {
	for _, node := range nodes {
		writeNode(result, source, node, depth)
	}
}

func writeNode(result *strings.Builder, source string, node forma.Node, depth int) {
	indent := strings.Repeat("  ", depth)

	switch current := node.(type) {
	case *forma.Element:
		writeElement(result, source, current, depth)
	case *forma.Fragment:
		writeFragment(result, source, current, depth)
	case *forma.Block:
		writeBlock(result, source, current, depth)
	case *forma.Text:
		fmt.Fprintf(result, "%s%q %s\n", indent, current.Text, spanOf(current.Span))
	case *forma.Expression:
		writeExpression(result, source, current, depth)
	case *forma.Comment:
		fmt.Fprintf(result, "%s<!--> %s\n", indent, spanOf(current.Span))
	case *forma.Doctype:
		fmt.Fprintf(result, "%s<!doctype> %s\n", indent, spanOf(current.Span))
	case *forma.Frontmatter:
		fmt.Fprintf(
			result,
			"%s--- %s code %s\n",
			indent,
			spanOf(current.Span),
			spanOf(current.Code),
		)
	default:
		fmt.Fprintf(result, "%s? %T\n", indent, node)
	}
}

func writeElement(result *strings.Builder, source string, element *forma.Element, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s<%s> %s open-end %d", indent, element.Name, spanOf(element.Span),
		element.OpenEnd)

	if element.SelfClosing {
		result.WriteString(" self-closing")
	}

	if element.EndTag != nil {
		fmt.Fprintf(result, " end-tag %s", spanOf(*element.EndTag))
	}

	if element.Content != forma.Normal {
		fmt.Fprintf(result, " %s", contentNames()[element.Content])
	}

	result.WriteString("\n")

	for _, attribute := range element.Attributes {
		writeAttribute(result, source, &attribute, depth+1)
	}

	for _, comment := range element.Comments {
		fmt.Fprintf(result, "%s  // %s\n", indent, spanOf(comment.Span))
	}

	writeNodes(result, source, element.Children, depth+1)
}

func writeFragment(
	result *strings.Builder,
	source string,
	fragment *forma.Fragment,
	depth int,
) {
	fmt.Fprintf(result, "%s<> %s open-end %d", strings.Repeat("  ", depth), spanOf(fragment.Span),
		fragment.OpenEnd)

	if fragment.EndTag != nil {
		fmt.Fprintf(result, " end-tag %s", spanOf(*fragment.EndTag))
	}

	result.WriteString("\n")
	writeNodes(result, source, fragment.Children, depth+1)
}

func writeBlock(result *strings.Builder, source string, block *forma.Block, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s#%s %s", indent, block.Name, spanOf(block.Span))

	if block.Void {
		result.WriteString(" void")
	}

	result.WriteString("\n")

	for index := range block.Branches {
		branch := &block.Branches[index]
		fmt.Fprintf(result, "%s  :%s %s name %s header %s %q open-end %d", indent, branch.Name,
			spanOf(branch.Span), spanOf(branch.NameSpan), spanOf(branch.Header),
			source[branch.Header.Start:branch.Header.End], branch.OpenEnd)

		if branch.EndTag != nil {
			fmt.Fprintf(result, " end-tag %s", spanOf(*branch.EndTag))
		}

		result.WriteString("\n")
		writeNodes(result, source, branch.Children, depth+2)
	}
}

func writeAttribute(
	result *strings.Builder,
	source string,
	attribute *forma.Attribute,
	depth int,
) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s@%s %s", indent, attribute.Name, spanOf(attribute.Span))

	switch {
	case attribute.Parts != nil:
		fmt.Fprintf(result, " parts %s", spanOf(attribute.ValueSpan))
	case attribute.HasValue && attribute.Expression == nil:
		fmt.Fprintf(result, " value %s %q", spanOf(attribute.ValueSpan), attribute.Value)
	default:
	}

	result.WriteString("\n")

	if attribute.Expression != nil {
		writeExpression(result, source, attribute.Expression, depth+1)
	}

	writeNodes(result, source, attribute.Parts, depth+1)
}

func writeExpression(
	result *strings.Builder,
	source string,
	expression *forma.Expression,
	depth int,
) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(result, "%s{} %s code %s", indent, spanOf(expression.Span), spanOf(expression.Code))

	for _, marker := range []struct {
		name string
		set  bool
	}{
		{"empty", expression.Empty},
		{"spread", expression.Spread},
		{"sole", expression.SoleElement},
	} {
		if marker.set {
			fmt.Fprintf(result, " %s", marker.name)
		}
	}

	result.WriteString("\n")
	writeNodes(result, source, expression.Children, depth+1)
}

func contentNames() map[forma.Content]string {
	return map[forma.Content]string{
		forma.Normal:           "normal",
		forma.Void:             "void",
		forma.RawText:          "raw-text",
		forma.EscapableRawText: "escapable-raw-text",
		forma.PlainText:        "plain-text",
		forma.Opaque:           "opaque",
	}
}
