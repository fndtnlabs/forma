package forma

import "slices"

type blockRole int

const (
	blockOpen blockRole = iota
	blockBranch
	blockEnd
)

type blockTag struct {
	role     blockRole
	void     bool
	name     string
	nameSpan Span
	header   Span
	implied  string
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
	opens func(b *builder) bool
	read  func(b *builder) token
	kinds []blockKind
}

func (b *builder) kindOf(name string) *blockKind {
	index := slices.IndexFunc(b.rules.blocks.kinds, func(kind blockKind) bool {
		return kind.name == name
	})
	if index < 0 {
		return nil
	}

	return &b.rules.blocks.kinds[index]
}

func (b *builder) declaresBranch(name string) bool {
	return slices.ContainsFunc(b.rules.blocks.kinds, func(kind blockKind) bool {
		return kind.branch(name) >= 0
	})
}

func (b *builder) opensBlock(content *readMode) bool {
	return content.blocks && b.rules.blocks.opens(b)
}

func (k *blockKind) branch(name string) int {
	if k == nil {
		return -1
	}

	return slices.IndexFunc(k.branches, func(branch branchKind) bool {
		return branch.name == name
	})
}

type branchSet uint8

func (s branchSet) with(branch int) branchSet {
	if branch < 0 {
		return s
	}

	return s | 1<<branch
}

func (s branchSet) endsBefore(kind *blockKind, branch int) bool {
	for index := range kind.branches {
		previous := &kind.branches[index]
		if s&(1<<index) != 0 && (previous.last || index == branch && previous.unique) {
			return true
		}
	}

	return false
}

func (b *builder) addBlock(next *token) {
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

	known := kind != nil && kind.void == tag.void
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

	opened := b.stack.spare()
	*opened = frame{
		block:     block,
		children:  &block.Branches[0].Children,
		branches:  branchSet(0).with(kind.branch(tag.implied)),
		content:   b.mode(),
		verbatim:  b.inVerbatim(),
		elsewhere: b.renderedElsewhere(),
	}
	b.push(opened)
}

func (b *builder) addBranch(next *token) {
	tag := next.block
	if !b.declaresBranch(tag.name) {
		b.report(next.Start, next.End, ErrUnknownBlock)

		return
	}

	top := b.stack.top()
	if top == nil || top.block == nil {
		b.report(next.Start, next.End, ErrMisplacedBranch)

		return
	}

	kind := b.kindOf(top.block.Name)

	branch := kind.branch(tag.name)
	if branch < 0 {
		b.report(next.Start, next.End, ErrMisplacedBranch)

		return
	}

	if top.branches.endsBefore(kind, branch) {
		b.report(next.Start, next.End, ErrDuplicateBranch)
	}

	block := top.block
	block.Branches[len(block.Branches)-1].End = next.Start
	block.Branches = append(block.Branches, Branch{
		Span:     next.Span,
		Name:     tag.name,
		NameSpan: tag.nameSpan,
		Header:   tag.header,
		OpenEnd:  next.End,
	})
	top.branches = top.branches.with(branch)
	top.children = &block.Branches[len(block.Branches)-1].Children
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

	if index < len(b.stack.frames)-1 {
		b.report(next.Start, next.End, ErrMisnestedEndTag)
	}

	b.popAbove(index, next.Start)

	endTag := next.Span
	b.pop(next.End, &endTag)
}

func closeBlock(block *Block, end int, endTag *Span) {
	last := &block.Branches[len(block.Branches)-1]
	last.End = end
	last.EndTag = endTag
	block.End = end
}
