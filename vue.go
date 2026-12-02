package forma

const vuePre = "v-pre"

// Vue returns a new [Dialect] of a Vue single-file component. Each root element other than an
// HTML <template> is [Opaque]; the template holds {{ }} interpolations, v-pre elements are
// verbatim, and directive names are checked. As in Vue's compiler, script, style, textarea and
// title hold raw text only outside SVG and MathML, only pre and textarea drop a leading line
// break, and the tree is built as written, without browser repairs.
func Vue() *Dialect {
	return &Dialect{
		Names:       Preserve,
		Content:     vueContent,
		Expressions: Interpolation{Open: "{{", Close: "}}"},
		Directives:  vueDirectives(),
		Verbatim:    vueVerbatim,
		rules:       vueRules(),
	}
}

func vueContent(tag Tag) Content {
	switch content := templateContent(&tag); {
	case content == Void:
		return Void
	case tag.Root && (tag.Name != templateElement || !writtenInHTML(&tag)):
		return Opaque
	case tag.Foreign:
		return Normal
	default:
		return content
	}
}

func vueVerbatim(tag Tag) bool {
	return containsAttribute(tag.Attributes, vuePre)
}

func vueRules() *presetRules {
	return &presetRules{
		skipDirectivesAfter: vuePre,
		leadingLineBreak: func(name string) bool {
			return oneOf(name, preElement, textareaElement)
		},
	}
}

func vueDirectives() []Directive {
	shorthands := []string{":", "@", "#", "."}
	directives := make([]Directive, 0, 1+len(shorthands))
	directives = append(directives, Directive{
		Prefix:          "v-",
		Named:           true,
		NameEnd:         ":.",
		DynamicArgument: true,
	})

	for _, shorthand := range shorthands {
		directives = append(directives, Directive{Prefix: shorthand, DynamicArgument: true})
	}

	return directives
}

func writtenInHTML(tag *Tag) bool {
	for _, attribute := range tag.Attributes {
		if attribute.Name == "lang" {
			return attribute.Value == "" || attribute.Value == "html"
		}
	}

	return true
}
