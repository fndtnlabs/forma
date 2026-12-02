package forma

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Astro returns a new [Dialect] of an Astro component: exact names, frontmatter, fragments and
// [JavaScript] expressions, read as Astro's compiler reads them. Script, style and is:raw
// elements hold raw text, title and textarea hold markup, and math elements are verbatim; a }
// that closes an expression starting with markup reports eof-in-expression after a </math>.
// Tags may hold space after a / or after the < of markup in code, as in </ div>, <A/ > and
// {< A/>}, and type arguments after their name, as in <A<T>>. Browser repairs are reported
// except around components, whose names start with an upper case letter or hold a dot, <slot>,
// and processed <style> elements, which Astro moves into the head.
func Astro() *Dialect {
	return &Dialect{
		Content:        astroContent,
		Expressions:    JavaScript{},
		Frontmatter:    true,
		Fragments:      true,
		BrowserRepairs: true,
		Verbatim:       astroVerbatim,
		Rendering:      astroRendering,
		rules:          astroRules(),
	}
}

func astroRules() *presetRules {
	return &presetRules{
		readsTextAfter: func(element *Element) bool {
			return element.Name == mathElement
		},
		tagNameStop:      "<",
		solidusSpace:     true,
		tagTypeArguments: true,
		codeTagSpace:     true,
	}
}

func astroContent(tag Tag) Content {
	switch content := templateContent(&tag); {
	case content == Void:
		return Void
	case content == RawText || containsAttribute(tag.Attributes, "is:raw"):
		return RawText
	default:
		return Normal
	}
}

func astroVerbatim(tag Tag) bool {
	return tag.Name == mathElement
}

func astroRendering(tag Tag) Rendering {
	switch tag.Name {
	case styleElement:
		if containsAttribute(tag.Attributes, "is:inline") {
			return RenderedAsWritten
		}

		return RenderedElsewhere
	case "slot":
		return RenderedUnknown
	default:
		if first, _ := utf8.DecodeRuneInString(tag.Name); strings.Contains(tag.Name, ".") ||
			unicode.IsUpper(first) {
			return RenderedUnknown
		}

		return RenderedAsWritten
	}
}
