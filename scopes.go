package forma

type scopes struct {
	paragraph    *frame
	link         *frame
	button       *frame
	unbroken     *frame
	selection    *frame
	ruby         *frame
	item         *frame
	term         *frame
	table        *frame
	inTable      bool
	inForm       bool
	outsideForms bool
}

func (b *builder) scopes() *scopes {
	if b.current == nil {
		return &b.unscoped
	}

	return &b.current.scopes
}

func (s *scopes) of(name string) *frame {
	switch name {
	case "p":
		return s.paragraph
	case "a":
		return s.link
	case buttonElement:
		return s.button
	case noBreakElement:
		return s.unbroken
	case selectElement:
		return s.selection
	case rubyElement:
		return s.ruby
	default:
		return nil
	}
}

func (s *scopes) endedBy(name string) *frame {
	switch {
	case name == "li":
		return s.item
	case oneOf(name, "dd", "dt"):
		return s.term
	case name == inputElement:
		return s.selection
	case isTablePart(name) && s.table != nil && endsTablePart(s.table.name, name):
		return s.table
	default:
		return nil
	}
}

func scopesOf(opened *frame) scopes {
	if opened.rendering == RenderedUnknown {
		return scopes{inTable: true, outsideForms: true}
	}

	var result scopes
	if opened.opener != nil {
		result = opened.opener.scopes
	}

	result.leave(opened)

	if opened.foreign() {
		return result
	}

	result.enter(opened)

	if opened.name == formElement {
		result.inForm = !result.outsideForms
	}

	if opensTableMode(opened.name) {
		result.table, result.inTable = opened, true
	}

	return result
}

func (s *scopes) leave(opened *frame) {
	if isScopeBoundary(opened.name, opened.space) {
		s.paragraph, s.button, s.unbroken, s.selection, s.ruby = nil, nil, nil, nil, nil
	}

	if isSpecial(opened.name, opened.space) &&
		(opened.foreign() || !oneOf(opened.name, addressElement, divElement, "p")) {
		s.item, s.term = nil, nil
	}

	if opened.foreign() {
		s.table, s.inTable = nil, true

		return
	}

	if isFormattingMarker(opened.name) {
		s.link = nil
	}

	if opened.name == templateElement {
		s.inForm, s.outsideForms = false, true
	}
}

func (s *scopes) enter(opened *frame) {
	switch opened.name {
	case "p":
		s.paragraph = opened
	case "a":
		s.link = opened
	case buttonElement:
		s.paragraph, s.button = nil, opened
	case noBreakElement:
		s.unbroken = opened
	case selectElement:
		s.selection = opened
	case rubyElement:
		s.ruby = opened
	case "li":
		s.item = opened
	case "dd", "dt":
		s.term = opened
	default:
	}
}
