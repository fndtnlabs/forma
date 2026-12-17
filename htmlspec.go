package forma

import (
	"slices"
	"strings"
)

const (
	documentElement      = "html"
	headElement          = "head"
	scriptElement        = "script"
	styleElement         = "style"
	templateElement      = "template"
	titleElement         = "title"
	textareaElement      = "textarea"
	formElement          = "form"
	captionElement       = "caption"
	colgroupElement      = "colgroup"
	theadElement         = "thead"
	tbodyElement         = "tbody"
	tfootElement         = "tfoot"
	optgroupElement      = "optgroup"
	foreignObjectElement = "foreignObject"
	annotationXMLElement = "annotation-xml"
	framesetElement      = "frameset"
	frameElement         = "frame"
	bodyElement          = "body"
	paramElement         = "param"
	colElement           = "col"
	optionElement        = "option"
	imgElement           = "img"
	inputElement         = "input"
	noframesElement      = "noframes"
	tableElement         = "table"
	metaElement          = "meta"
	noscriptElement      = "noscript"
	divElement           = "div"
	blockquoteElement    = "blockquote"
	menuElement          = "menu"
	preElement           = "pre"
	baseElement          = "base"
	basefontElement      = "basefont"
	bgsoundElement       = "bgsound"
	rubyElement          = "ruby"
	selectElement        = "select"
	linkElement          = "link"
	embedElement         = "embed"
	mathElement          = "math"
	rtcElement           = "rtc"
	svgElement           = "svg"
	addressElement       = "address"
	articleElement       = "article"
	asideElement         = "aside"
	dialogElement        = "dialog"
	fieldsetElement      = "fieldset"
	fontElement          = "font"
	footerElement        = "footer"
	headerElement        = "header"
	hgroupElement        = "hgroup"
	keygenElement        = "keygen"
	listingElement       = "listing"
	mainElement          = "main"
	navElement           = "nav"
	sectionElement       = "section"
)

type namespace int

const (
	htmlNamespace namespace = iota
	svgNamespace
	mathNamespace
)

func closesParagraph(name string) bool {
	switch name {
	case addressElement,
		articleElement,
		asideElement,
		blockquoteElement,
		"center",
		"details",
		dialogElement,
		"dir",
		divElement,
		"dl",
		fieldsetElement,
		"figcaption",
		"figure",
		footerElement,
		headerElement,
		hgroupElement,
		mainElement,
		menuElement,
		navElement,
		"ol",
		"p",
		"search",
		sectionElement,
		"summary",
		"ul",
		"h1",
		"h2",
		"h3",
		"h4",
		"h5",
		"h6",
		preElement,
		listingElement,
		formElement,
		tableElement,
		"hr",
		"xmp",
		"plaintext",
		"li",
		"dd",
		"dt":
		return true
	default:
		return false
	}
}

func paragraphClosers() []string {
	return []string{
		addressElement,
		articleElement,
		asideElement,
		blockquoteElement,
		divElement,
		"dl",
		fieldsetElement,
		footerElement,
		formElement,
		"h1",
		"h2",
		"h3",
		"h4",
		"h5",
		"h6",
		headerElement,
		hgroupElement,
		"hr",
		mainElement,
		navElement,
		"ol",
		"p",
		preElement,
		sectionElement,
		tableElement,
		"ul",
	}
}

func isHeadContent(name string) bool {
	switch name {
	case baseElement,
		basefontElement,
		bgsoundElement,
		linkElement,
		metaElement,
		noframesElement,
		noscriptElement,
		scriptElement,
		styleElement,
		templateElement,
		titleElement:
		return true
	default:
		return false
	}
}

func movesIntoHead(name string) bool {
	return isHeadContent(name) && name != noscriptElement
}

func isTableContent(name string) bool {
	switch name {
	case captionElement, colgroupElement, colElement, tbodyElement, theadElement, tfootElement,
		"tr", "td", "th", scriptElement, styleElement, templateElement, formElement:
		return true
	default:
		return false
	}
}

func isTableContext(name string) bool {
	return oneOf(name, tableElement, tbodyElement, theadElement, tfootElement, "tr")
}

func nestsBySelf(name string) bool {
	return oneOf(name, "a", "button", "nobr", selectElement)
}

func dropsLeadingLineBreak(name string) bool {
	return oneOf(name, preElement, listingElement, textareaElement)
}

func isScopeBoundary(name string, space namespace) bool {
	switch space {
	case mathNamespace:
		return isMathMLTextIntegrationPoint(name) || name == annotationXMLElement
	case svgNamespace:
		return oneOf(name, foreignObjectElement, "desc", titleElement)
	case htmlNamespace:
	}

	switch name {
	case "applet", captionElement, documentElement, tableElement, "td", "th", "marquee", "object",
		selectElement, templateElement:
		return true
	default:
		return false
	}
}

func isFormattingMarker(name string) bool {
	return oneOf(name, "applet", "marquee", "object", templateElement, "td", "th", captionElement)
}

func isSpecial(name string, space namespace) bool {
	if space != htmlNamespace {
		return isScopeBoundary(name, space)
	}

	return closesParagraph(name) && name != dialogElement || isHeadContent(name) ||
		isVoidElement(name) || isTablePart(name) || isScopeBoundary(name, space) ||
		oneOf(name, bodyElement, "button", frameElement, framesetElement, headElement, "iframe",
			keygenElement, "noembed", paramElement, textareaElement)
}

func isMathMLTextIntegrationPoint(name string) bool {
	return oneOf(name, "mi", "mo", "mn", "ms", "mtext")
}

func isHTMLIntegrationPoint(name string, space namespace, attributes []Attribute) bool {
	switch {
	case space == svgNamespace:
		return oneOf(name, foreignObjectElement, "desc", titleElement)
	case space != mathNamespace || name != annotationXMLElement:
		return false
	default:
	}

	for _, attribute := range attributes {
		if asciiEqualFold(attribute.Name, "encoding") {
			return asciiEqualFold(attribute.Value, "text/html") ||
				asciiEqualFold(attribute.Value, "application/xhtml+xml")
		}
	}

	return false
}

func breaksOutOfForeignContent(name string, attributes []Attribute) bool {
	switch name {
	case "b",
		"big",
		blockquoteElement,
		"body",
		"br",
		"center",
		"code",
		"dd",
		divElement,
		"dl",
		"dt",
		"em",
		embedElement,
		"h1",
		"h2",
		"h3",
		"h4",
		"h5",
		"h6",
		headElement,
		"hr",
		"i",
		imgElement,
		"li",
		listingElement,
		menuElement,
		metaElement,
		"nobr",
		"ol",
		"p",
		preElement,
		rubyElement,
		"s",
		"small",
		"span",
		"strong",
		"strike",
		"sub",
		"sup",
		tableElement,
		"tt",
		"u",
		"ul",
		"var":
		return true
	case fontElement:
		return slices.ContainsFunc(attributes, func(attribute Attribute) bool {
			return asciiEqualFold(attribute.Name, "color") ||
				asciiEqualFold(attribute.Name, "face") || asciiEqualFold(attribute.Name, "size")
		})
	default:
		return false
	}
}

func isTablePart(name string) bool {
	switch name {
	case captionElement, colElement, colgroupElement, tbodyElement, "td", tfootElement, "th",
		theadElement, "tr":
		return true
	default:
		return false
	}
}

func opensTableMode(name string) bool {
	return name == tableElement || name == templateElement ||
		isTablePart(name) && name != colElement
}

func endsTablePart(open, next string) bool {
	switch open {
	case "td", "th", captionElement:
		return isTablePart(next)
	case "tr":
		return isTablePart(next) && next != "td" && next != "th"
	case theadElement, tbodyElement, tfootElement:
		return oneOf(next, captionElement, colElement, colgroupElement, tbodyElement, tfootElement,
			theadElement)
	default:
		return false
	}
}

func endsCurrent(open, next string) bool {
	switch open {
	case headElement:
		return !isHeadContent(next)
	case colgroupElement:
		return next != colElement && next != templateElement
	case optionElement:
		return next == optionElement || next == optgroupElement
	default:
		return false
	}
}

func endsImplied(name string) bool {
	switch name {
	case "dd", "dt", "li", optgroupElement, optionElement, "p", "rb", "rp", "rt", rtcElement:
		return true
	default:
		return false
	}
}

func impliedEndScope(next string) string {
	switch next {
	case "rb", "rp", "rt", rtcElement:
		return rubyElement
	case optionElement, optgroupElement, "hr":
		return selectElement
	default:
		return ""
	}
}

func survivesImpliedEnds(open, next string) bool {
	return open == rtcElement && (next == "rp" || next == "rt") ||
		open == optgroupElement && next == optionElement
}

func isHeading(name string) bool {
	return len(name) == len("h1") && name[0] == 'h' && '1' <= name[1] && name[1] <= '6'
}

func unprefixed(name string) string {
	return name[strings.LastIndexByte(name, ':')+1:]
}

func isForeignName(name string) bool {
	switch name {
	case "altGlyph", "altGlyphDef", "altGlyphItem", "animate", "animateColor", "animateMotion",
		"animateTransform", "circle", "clipPath", "color-profile", "cursor", "defs", "desc",
		"discard", "ellipse", "feBlend", "feColorMatrix", "feComponentTransfer", "feComposite",
		"feConvolveMatrix", "feDiffuseLighting", "feDisplacementMap", "feDistantLight",
		"feDropShadow", "feFlood", "feFuncA", "feFuncB", "feFuncG", "feFuncR", "feGaussianBlur",
		"feImage", "feMerge", "feMergeNode", "feMorphology", "feOffset", "fePointLight",
		"feSpecularLighting", "feSpotLight", "feTile", "feTurbulence", "filter", fontElement,
		"font-face", "font-face-format", "font-face-name", "font-face-src", "font-face-uri",
		foreignObjectElement, "g", "glyph", "glyphRef", "hatch", "hatchpath", "hkern", "image",
		"line", "linearGradient", "marker", "mask", "mesh", "meshgradient", "meshpatch", "meshrow",
		"metadata", "missing-glyph", "mpath", "path", "pattern", "polygon", "polyline",
		"radialGradient", "rect", "set", "solidcolor", "stop", "svg", "switch", "symbol", "text",
		"textPath", "tref", "tspan", "unknown", "use", "view", "vkern", "annotation",
		annotationXMLElement, "maction", "math", "merror", "mfrac", "mi",
		"mmultiscripts", "mn", "mo", "mover", "mpadded", "mphantom", "mprescripts", "mroot",
		"mrow", "ms", "mspace", "msqrt", "mstyle", "msub", "msubsup", "msup", "mtable", "mtd",
		"mtext", "mtr", "munder", "munderover", "semantics":
		return true
	default:
		return false
	}
}

func isVoidElement(name string) bool {
	switch name {
	case "area",
		baseElement,
		"br",
		colElement,
		embedElement,
		"hr",
		imgElement,
		inputElement,
		linkElement,
		metaElement,
		"source",
		"track",
		"wbr":
		return true
	default:
		return false
	}
}

func adjustedSVGName(lower string) string {
	for _, name := range [...]string{
		"altGlyph", "altGlyphDef", "altGlyphItem", "animateColor", "animateMotion",
		"animateTransform", "clipPath", "feBlend", "feColorMatrix", "feComponentTransfer",
		"feComposite", "feConvolveMatrix", "feDiffuseLighting", "feDisplacementMap",
		"feDistantLight", "feDropShadow", "feFlood", "feFuncA", "feFuncB", "feFuncG", "feFuncR",
		"feGaussianBlur", "feImage", "feMerge", "feMergeNode", "feMorphology", "feOffset",
		"fePointLight", "feSpecularLighting", "feSpotLight", "feTile", "feTurbulence",
		foreignObjectElement, "glyphRef", "linearGradient", "radialGradient", "textPath",
	} {
		if asciiEqualFold(name, lower) {
			return name
		}
	}

	return lower
}

func htmlContent(tag Tag) Content {
	if tag.Foreign {
		return Normal
	}

	switch name := asciiLower(tag.Name); name {
	case basefontElement, bgsoundElement, frameElement, keygenElement, paramElement:
		return Void
	case scriptElement, styleElement, "xmp", "iframe", "noembed", noframesElement, noscriptElement:
		return RawText
	case textareaElement, titleElement:
		return EscapableRawText
	case "plaintext":
		return PlainText
	default:
		if isVoidElement(name) {
			return Void
		}

		return Normal
	}
}

func templateContent(tag *Tag) Content {
	switch tag.Name {
	case "param":
		return Void
	case scriptElement, styleElement:
		return RawText
	case textareaElement, titleElement:
		return EscapableRawText
	default:
		if isVoidElement(tag.Name) {
			return Void
		}

		return Normal
	}
}
