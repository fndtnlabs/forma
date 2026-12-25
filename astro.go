package forma

import (
	"strings"
	"unicode/utf8"
)

// Astro returns a new [Dialect] of an Astro component: exact names, frontmatter, fragments and
// [JavaScript] expressions, read as Astro's compiler reads them. Script, style and is:raw
// elements hold raw text, title and textarea hold markup, and math elements are verbatim; a }
// that closes an expression starting with markup reports eof-in-expression after a </math>.
// Tags may hold space after a / or after the < of markup in code, as in </ div>, <A/ > and
// {< A/>}, comments wherever JavaScript allows them around their name and attributes, as in
// <A /* b */ c>, and type arguments after their name, as in <A<T>>. The name of a tag that starts markup
// in code may start as an identifier does, as in {<_A/>}, which reports
// invalid-first-character-of-tag-name unless it is a component, because a browser reads the
// rendered < as text. Browser repairs are reported except around components, whose names start
// with an upper case ASCII letter or hold a dot, <slot>, and processed <style> elements, which
// Astro moves into the head.
func Astro() *Dialect {
	return &Dialect{
		Content:        astroContent,
		Expressions:    JavaScript{},
		Frontmatter:    true,
		TagComments:    true,
		Fragments:      true,
		BrowserRepairs: true,
		Verbatim:       astroVerbatim,
		Rendering:      astroRendering,
		rules:          astroRules(),
	}
}

func astroRules() presetRules {
	return presetRules{
		readsTextAfter: func(element *Element) bool {
			return element.Name == mathElement
		},
		solidusSpace:     true,
		tagTypeArguments: true,
		jsxNames:         true,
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
			'A' <= first && first <= 'Z' {
			return RenderedUnknown
		}

		return RenderedAsWritten
	}
}
