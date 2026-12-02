package forma

// HTML returns a new [Dialect] of an HTML document as a browser reads it: folded names, HTML's
// content models, only void and foreign elements closing themselves, and every place where a
// browser would restructure the markup reported.
func HTML() *Dialect {
	return &Dialect{
		Names:          Fold,
		Content:        htmlContent,
		SelfClosing:    htmlSelfClosing,
		BrowserRepairs: true,
	}
}

func htmlSelfClosing(tag Tag) bool {
	return tag.Foreign || tag.Rendering != RenderedAsWritten
}
