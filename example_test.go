package forma_test

import (
	"fmt"

	"github.com/fndtnlabs/forma"
)

func Example() {
	source := "<ul>\n  <li>One\n  <li>Two</li>\n</ul>"
	document := forma.Parse(source, forma.HTML())

	for _, found := range document.Errors {
		fmt.Println(found.Code, source[found.Start:found.End])
	}

	for element := range document.Elements() {
		fmt.Println(element.Name, element.Span)
	}
	// Output:
	// implied-end <li>
	// ul {0 35}
	// li {7 30}
	// li {17 29}
}

func ExampleDocument_Elements() {
	source := `<Card title={<b>Hi</b>}>{items.map((item) => <li>{item}</li>)}</Card>`
	document := forma.Parse(source, forma.Astro())

	for element := range document.Elements() {
		parent := "root"
		if element.Parent != nil {
			parent = element.Parent.Name
		}

		fmt.Printf("%s in %s, start tag %q\n", element.Name, parent,
			source[element.Start:element.OpenEnd])
	}
	// Output:
	// Card in root, start tag "<Card title={<b>Hi</b>}>"
	// b in Card, start tag "<b>"
	// li in Card, start tag "<li>"
}

func ExampleDialect() {
	dialect := forma.Vue()
	dialect.Expressions = forma.Interpolation{Open: "[[", Close: "]]"}

	document := forma.Parse("<template>[[ total ]] {{ kept }}</template>", dialect)

	for element := range document.Elements() {
		for _, child := range element.Children {
			switch node := child.(type) {
			case *forma.Expression:
				fmt.Printf("expression %q\n", document.Source[node.Code.Start:node.Code.End])
			case *forma.Text:
				fmt.Printf("text %q\n", node.Text)
			default:
			}
		}
	}
	// Output:
	// expression " total "
	// text " {{ kept }}"
}

func ExampleParse_html() {
	source := "<table><tr><td>a</td></tr>b</table><p><div></div></p>"
	document := forma.Parse(source, forma.HTML())

	for _, found := range document.Errors {
		fmt.Printf("%s at %d: %s\n", found.Code, found.Start, source[found.Start:found.End])
	}
	// Output:
	// foster-parented-content at 26: b
	// implied-paragraph-end at 38: <div>
}

func ExampleParse_vue() {
	source := "<template><p v-if=\"ok\">{{ message }}</p></template>\n" +
		"<script>const a = '<p>'</script>"
	document := forma.Parse(source, forma.Vue())

	for _, root := range document.Roots {
		if element, ok := root.(*forma.Element); ok {
			fmt.Println(element.Name, element.Content == forma.Opaque, len(element.Children))
		}
	}
	// Output:
	// template false 1
	// script true 0
}

func ExampleParse_astro() {
	source := "---\nconst items = [1, 2]\n---\n<ul>{items.map((item) => <li>{item}</li>)}</ul>"
	document := forma.Parse(source, forma.Astro())

	if frontmatter, ok := document.Roots[0].(*forma.Frontmatter); ok {
		fmt.Printf("frontmatter %q\n", source[frontmatter.Code.Start:frontmatter.Code.End])
	}

	for element := range document.Elements() {
		fmt.Println(element.Name)
	}
	// Output:
	// frontmatter "\nconst items = [1, 2]\n"
	// ul
	// li
}

func ExampleParse_svelte() {
	source := `{#if user}<p class="greeting {tone}">Hi {user.name}</p>{:else}<li>Log in{/if}`
	document := forma.Parse(source, forma.Svelte())

	block, ok := document.Roots[0].(*forma.Block)
	if !ok {
		return
	}

	for index := range block.Branches {
		branch := &block.Branches[index]
		fmt.Printf("branch %s %q\n", branch.Name, source[branch.Header.Start:branch.Header.End])
	}

	for element := range document.Elements() {
		for _, attribute := range element.Attributes {
			fmt.Printf("%s %s has %d parts\n", element.Name, attribute.Name, len(attribute.Parts))
		}
	}

	for _, found := range document.Errors {
		fmt.Printf("%s at %d: %s\n", found.Code, found.Start, source[found.Start:found.End])
	}
	// Output:
	// branch if "user"
	// branch else ""
	// p class has 2 parts
	// misnested-end-tag at 72: {/if}
}

func ExampleParse_angular() {
	source := `@if (user; as u) {<p title="Hi {{ u.name }}">{n, plural, =1 {one} other {many}}</p>}` +
		` @else {<app-login/>}`
	document := forma.Parse(source, forma.Angular())

	block, ok := document.Roots[0].(*forma.Block)
	if !ok {
		return
	}

	for index := range block.Branches {
		branch := &block.Branches[index]
		fmt.Printf("branch %s %q ends with %q\n", branch.Name,
			source[branch.Header.Start:branch.Header.End],
			source[branch.EndTag.Start:branch.EndTag.End])
	}

	paragraph, ok := block.Branches[0].Children[0].(*forma.Element)
	if !ok {
		return
	}

	title := paragraph.Attributes[0]
	fmt.Printf("%s has %d parts\n", title.Name, len(title.Parts))

	if message, ok := paragraph.Children[0].(*forma.Block); ok {
		fmt.Printf("ICU %s on %q with %d cases\n", message.Name,
			source[message.Branches[0].Header.Start:message.Branches[0].Header.End],
			len(message.Branches[0].Children))
	}

	fmt.Println(len(document.Errors), "errors")
	// Output:
	// branch if "user; as u" ends with "}"
	// branch else "" ends with "}"
	// title has 2 parts
	// ICU plural on "n" with 2 cases
	// 0 errors
}
