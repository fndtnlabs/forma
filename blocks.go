package forma

import "slices"

const (
	elseBranch   = "else"
	elseIfBranch = "else if"
)

type blockRole int

const (
	blockOpen blockRole = iota
	blockBranch
	blockEnd
)

type blockTag struct {
	role       blockRole
	void       bool
	checked    bool
	lenient    bool
	incomplete bool
	name       string
	nameSpan   Span
	header     Span
	implied    string
	leading    []Node
	built      *Block
}

type blockKind struct {
	name     string
	void     bool
	branches []branchKind
}

type branchKind struct {
	name   string
	unique bool
	last   bool
}

type blockSyntax struct {
	opens  func(b *builder) bool
	breaks func(b *builder) bool
	read   func(b *builder) token
	check  func(b *builder, tag *blockTag, at Span)
	add    func(b *builder, tag *blockTag, at Span) bool
	awaits func(b *builder) bool
	hold   func(b *builder, next *token) bool
	settle func(b *builder) bool
	kinds  []blockKind
}

func (b *builder) kindOf(name string) *blockKind {
	index := slices.IndexFunc(b.blocks.kinds, func(kind blockKind) bool {
		return kind.name == name
	})
	if index < 0 {
		return nil
	}

	return &b.blocks.kinds[index]
}

func (b *builder) declaresBranch(name string) bool {
	return slices.ContainsFunc(b.blocks.kinds, func(kind blockKind) bool {
		return kind.branch(name) != nil
	})
}

func (b *builder) popInside(index int, span Span) {
	if index < len(b.stack)-1 {
		b.report(span.Start, span.End, ErrMisnestedEndTag)
	}

	for index < len(b.stack)-1 {
		b.pop(span.Start, nil)
	}
}

func (b *builder) openBlockIndex(name string) int {
	return b.innermostOpen(func(open *frame) bool {
		return open.block != nil && (open.block.Name == name || name == "")
	})
}

func (b *builder) opensBlock(content *readMode) bool {
	return content.blocks && b.blocks.opens(b)
}

func (b *builder) breaksText(content *readMode) bool {
	return content.blocks && b.blocks.breaks(b)
}

func (b *builder) awaitBranch(next *token) bool {
	if b.blocks.awaits == nil || !b.blocks.awaits(b) {
		return false
	}

	held := *next

	return b.blocks.hold(b, &held)
}

func (b *builder) settlePendingBlock() bool {
	return b.blocks != nil && b.blocks.settle != nil && b.blocks.settle(b)
}

func (kind *blockKind) branch(name string) *branchKind {
	if kind == nil {
		return nil
	}

	index := slices.IndexFunc(kind.branches, func(branch branchKind) bool {
		return branch.name == name
	})
	if index < 0 {
		return nil
	}

	return &kind.branches[index]
}

func (b *builder) addBlock(next *token) {
	if b.blocks.check != nil {
		b.blocks.check(b, next.block, next.Span)
	}

	if b.blocks.add != nil && b.blocks.add(b, next.block, next.Span) {
		return
	}

	switch next.block.role {
	case blockBranch:
		b.addBranch(next)
	case blockEnd:
		b.endBlock(next)
	case blockOpen:
		b.openBlock(next)
	}
}

func (b *builder) openBlock(next *token) {
	tag := next.block
	b.checkContent(next.Span)

	kind := b.kindOf(tag.name)

	known := tag.checked || kind != nil && kind.void == tag.void
	if !known {
		b.report(next.Start, next.End, ErrUnknownBlock)
	}

	block := &Block{
		Span: next.Span,
		Name: tag.name,
		Void: !known || tag.void,
		Branches: []Branch{{
			Span:     next.Span,
			Name:     tag.name,
			NameSpan: tag.nameSpan,
			Header:   tag.header,
			OpenEnd:  next.End,
		}},
	}
	b.appendChild(block)

	if block.Void {
		return
	}

	b.stack = append(b.stack, &frame{
		block:     block,
		implied:   tag.implied,
		content:   b.mode(),
		verbatim:  b.inVerbatim(),
		elsewhere: b.renderedElsewhere(),
	})
}

func (b *builder) addBranch(next *token) {
	tag := next.block
	if !b.declaresBranch(tag.name) {
		b.report(next.Start, next.End, ErrUnknownBlock)

		return
	}

	top := b.top()
	if top == nil || top.block == nil {
		b.report(next.Start, next.End, ErrMisplacedBranch)

		return
	}

	kind := b.kindOf(top.block.Name)

	branch := kind.branch(tag.name)
	if branch == nil {
		b.report(next.Start, next.End, ErrMisplacedBranch)

		return
	}

	if !tag.lenient && top.repeats(kind, branch) {
		b.report(next.Start, next.End, ErrDuplicateBranch)
	}

	block := top.block
	if last := &block.Branches[len(block.Branches)-1]; last.EndTag == nil {
		last.End = next.Start
	}

	block.Branches = append(block.Branches, Branch{
		Span:     next.Span,
		Name:     tag.name,
		NameSpan: tag.nameSpan,
		Header:   tag.header,
		OpenEnd:  next.End,
		Leading:  tag.leading,
	})
}

func (open *frame) repeats(kind *blockKind, branch *branchKind) bool {
	ends := func(name string) bool {
		previous := kind.branch(name)

		return previous != nil && (previous.last || name == branch.name && branch.unique)
	}
	if ends(open.implied) {
		return true
	}

	for index := range open.block.Branches[1:] {
		if ends(open.block.Branches[index+1].Name) {
			return true
		}
	}

	return false
}

func (b *builder) endBlock(next *token) {
	name := next.block.name
	if kind := b.kindOf(name); kind == nil || kind.void {
		b.report(next.Start, next.End, ErrUnknownBlock)

		return
	}

	index := b.openBlockIndex(name)
	if index < 0 {
		b.report(next.Start, next.End, ErrEndTagWithoutOpenBlock)

		return
	}

	b.popInside(index, next.Span)

	endTag := next.Span
	b.pop(next.End, &endTag)
}

func closeBlock(block *Block, end int, endTag *Span) {
	last := &block.Branches[len(block.Branches)-1]
	last.End = end
	last.EndTag = endTag
	block.End = end
}
