package forma

type frame struct {
	element        *Element
	block          *Block
	children       *[]Node
	opener         *frame
	name           string
	content        readMode
	rendering      Rendering
	space          namespace
	nesting        int
	scopes         scopes
	surroundings   surroundings
	branches       branchSet
	fragment       bool
	verbatim       bool
	undecoded      bool
	elsewhere      bool
	readAsText     bool
	integratesHTML bool
	closed         bool
}

type surroundings struct {
	parent       string
	textParent   string
	ancestors    ancestorSet
	inHead       bool
	inShadowRoot bool
	slotted      bool
}

type ancestorSet uint32

func (f *frame) holdsElement() bool {
	return !f.fragment && f.block == nil
}

func (f *frame) foreign() bool {
	return f.space != htmlNamespace
}

func (f *frame) is(name string) bool {
	return f.space == htmlNamespace && f.name == name
}

func (f *frame) integratesText() bool {
	return f.space == mathNamespace && isMathMLTextIntegrationPoint(f.name)
}

func (f *frame) opening() Span {
	if f.block != nil {
		return Span{f.block.Start, f.block.Branches[0].OpenEnd}
	}

	return Span{f.element.Start, f.element.OpenEnd}
}

type frameName struct {
	block bool
	name  string
}

type shadowedFrame struct {
	name  frameName
	depth int
}

type frameStack struct {
	frames    []*frame
	fragments []int
	blocks    []int
	depths    map[frameName]int
	shadowed  []shadowedFrame
}

func (s *frameStack) empty() bool {
	return len(s.frames) == 0
}

func (s *frameStack) top() *frame {
	if len(s.frames) == 0 {
		return nil
	}

	return s.frames[len(s.frames)-1]
}

func (s *frameStack) spare() *frame {
	if depth := len(s.frames); depth < cap(s.frames) {
		if popped := s.frames[:depth+1][depth]; popped != nil {
			return popped
		}
	}

	return &frame{}
}

func (s *frameStack) push(opened *frame) {
	s.frames = append(s.frames, opened)

	switch {
	case opened.fragment:
		s.fragments = append(s.fragments, len(s.frames))
	case opened.block != nil:
		s.blocks = append(s.blocks, len(s.frames))
	default:
	}
}

func (s *frameStack) pop() *frame {
	last := len(s.frames) - 1
	top := s.frames[last]
	s.frames = s.frames[:last]

	switch {
	case top.fragment:
		s.fragments = s.fragments[:len(s.fragments)-1]
	case top.block != nil:
		s.blocks = s.blocks[:len(s.blocks)-1]
	default:
	}

	if len(s.shadowed) > last {
		s.depths[s.shadowed[last].name] = s.shadowed[last].depth
		s.shadowed = s.shadowed[:last]
	}

	return top
}

func (s *frameStack) register(name frameName) {
	if s.depths == nil {
		s.depths = map[frameName]int{}
	}

	s.shadowed = append(s.shadowed, shadowedFrame{name: name, depth: s.depths[name]})
	s.depths[name] = len(s.shadowed)
}

func (s *frameStack) indexInFragment(depth int) int {
	if len(s.fragments) > 0 && depth < s.fragments[len(s.fragments)-1] {
		return -1
	}

	return depth - 1
}

func (s *frameStack) innermostBlock() int {
	if len(s.blocks) == 0 {
		return -1
	}

	return s.indexInFragment(s.blocks[len(s.blocks)-1])
}

func (b *builder) openElementIndex(name string) int {
	if top := b.stack.top(); top != nil && top.holdsElement() &&
		b.sameName(top.element.Name, name) {
		return len(b.stack.frames) - 1
	}

	return b.openIndex(frameName{name: b.comparableName(name)})
}

func (b *builder) openBlockIndex(name string) int {
	if top := b.stack.top(); top != nil && top.block != nil && top.block.Name == name {
		return len(b.stack.frames) - 1
	}

	return b.openIndex(frameName{block: true, name: name})
}

func (b *builder) openIndex(name frameName) int {
	for _, open := range b.stack.frames[len(b.stack.shadowed):] {
		if open.block != nil {
			b.stack.register(frameName{block: true, name: open.block.Name})

			continue
		}

		b.stack.register(frameName{name: b.comparableName(open.element.Name)})
	}

	return b.stack.indexInFragment(b.stack.depths[name])
}
