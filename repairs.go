package forma

func (b *builder) checkTextPosition(text *token) {
	if !b.dialect.BrowserRepairs || !b.mode().markup {
		return
	}

	switch current := b.currentName(); {
	case isTableContext(current) || current == colgroupElement:
		b.report(text.Start, text.End, ErrFosterParentedContent)
	case current == headElement:
		b.report(text.Start, text.End, ErrTextInHead)
	case current == framesetElement || b.framesetEnd && b.atDocumentLevel():
		b.report(text.Start, text.End, ErrIgnoredContent)
	default:
	}
}

func (b *builder) repairNamespace(open *token, space namespace) namespace {
	if space == htmlNamespace {
		switch {
		case asciiEqualFold(open.name, svgElement):
			return svgNamespace
		case asciiEqualFold(open.name, mathElement):
			return mathNamespace
		default:
			return space
		}
	}

	if !breaksOutOfForeignContent(asciiLower(open.name), open.attributes) {
		return space
	}

	b.report(open.Start, open.End, ErrImpliedEnd)
	b.closeForeignContent()

	return htmlNamespace
}

func (b *builder) closeForeignContent() {
	for b.current != nil && b.current.nesting == b.nesting && b.current.foreign() &&
		!b.current.integratesHTML && !b.current.integratesText() {
		b.current.closed = true
		b.current = b.current.opener
	}
}

func (b *builder) browserName(name, written string, space namespace) string {
	if b.dialect.Names != Fold {
		name = foldedName(written, space)
	}

	if name == "image" && space == htmlNamespace {
		return imgElement
	}

	return name
}

func (b *builder) repair(name string, open *token) bool {
	renamed := name == imgElement && !asciiEqualFold(open.name, imgElement)
	if renamed {
		b.report(open.Start, open.End, ErrRenamedElement)
	}

	b.closeImplied(name, open)

	switch {
	case b.ignoresStartTag(name):
		b.report(open.Start, open.End, ErrIgnoredContent)
	case !b.closesForBrowser(name, open):
		return b.checkPosition(name, open) || renamed
	default:
	}

	return renamed
}

func (b *builder) closeImplied(name string, open *token) {
	target := b.impliedEnd(name)
	if target == nil {
		return
	}

	if last := len(b.errors) - 1; last < 0 ||
		b.errors[last] != (Error{Span: open.Span, Code: ErrImpliedEnd}) {
		b.report(open.Start, open.End, ErrImpliedEnd)
	}

	for target != nil && b.markClosed(target) {
		target = b.impliedEnd(name)
	}
}

func (b *builder) impliedEnd(name string) *frame {
	if b.current != nil && b.current.space == htmlNamespace &&
		b.endsCurrent(b.current.name, name) {
		return b.current
	}

	return b.scopes().endedBy(name)
}

func (b *builder) endsCurrent(current, next string) bool {
	if endsCurrent(current, next) {
		return true
	}

	scope := impliedEndScope(next)

	return scope != "" && endsImplied(current) && !survivesImpliedEnds(current, next) &&
		b.scopes().of(scope) != nil
}

func (b *builder) ignoresStartTag(name string) bool {
	switch {
	case isTablePart(name):
		return b.outsideTables()
	case b.currentName() == framesetElement:
		return !oneOf(name, framesetElement, frameElement, noframesElement)
	case name == documentElement:
		return b.started || b.current != nil
	case oneOf(name, bodyElement, framesetElement):
		return b.bodyStarted || !b.atDocumentLevel()
	case name == frameElement:
		return true
	default:
		return b.framesetEnd && name != noframesElement
	}
}

func (b *builder) outsideTables() bool {
	if b.current == nil {
		return b.doctypeSeen
	}

	return !b.current.scopes.inTable
}

func (b *builder) closesForBrowser(name string, open *token) bool {
	closed := nestsBySelf(name) && b.closesFor(name, ErrNestedElement, open)

	if name == formElement && b.scopes().inForm {
		b.report(open.Start, open.End, ErrNestedElement)

		closed = true
	}

	if closesParagraph(name) && b.closesFor("p", ErrImpliedParagraphEnd, open) {
		closed = true
	}

	if current := b.current; isHeading(name) && current != nil &&
		current.space == htmlNamespace && isHeading(current.name) {
		b.report(open.Start, open.End, ErrNestedElement)
		b.markClosed(current)

		closed = true
	}

	return closed
}

func (b *builder) closesFor(target string, code ErrorCode, open *token) bool {
	found := b.scopes().of(target)
	if found == nil {
		return false
	}

	b.report(open.Start, open.End, code)
	b.markClosed(found)

	return true
}

func (b *builder) checkPosition(name string, open *token) bool {
	switch {
	case name == formElement && isTableContext(b.currentName()):
		b.report(open.Start, open.End, ErrFosterParentedContent)

		return true
	case b.fostersParent(name, open):
		b.report(open.Start, open.End, ErrFosterParentedContent)
	case b.misplacesHeadContent(name):
		b.report(open.Start, open.End, ErrMisplacedHeadElement)
	default:
	}

	return false
}

func (b *builder) fostersParent(name string, open *token) bool {
	return isTableContext(b.currentName()) && !isTableContent(name) &&
		(name != inputElement || !isHiddenInput(open))
}

func isHiddenInput(open *token) bool {
	for _, written := range open.attributes {
		if asciiEqualFold(written.Name, "type") {
			return asciiEqualFold(written.Value, "hidden")
		}
	}

	return false
}

func (b *builder) misplacesHeadContent(name string) bool {
	if name == headElement {
		return !b.headable
	}

	return b.headClosed && !b.bodyStarted && b.atDocumentLevel() && movesIntoHead(name)
}

func (b *builder) trackDocument(name string) {
	inHead := isHeadContent(name)
	if b.headClosed {
		inHead = movesIntoHead(name)
	}

	b.headable = b.headable && name == documentElement
	b.bodyStarted = b.bodyStarted || b.atDocumentLevel() && !inHead &&
		name != headElement && name != documentElement
}
