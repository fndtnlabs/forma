package forma

import (
	"regexp"
	"slices"
	"strings"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	forBlock          = "for"
	switchBlock       = "switch"
	caseBlock         = "case"
	defaultBlock      = "default"
	neverBlock        = "default never"
	deferBlock        = "defer"
	boundaryBlock     = "boundary"
	contentBlock      = "content"
	letBlock          = "let"
	emptyBranch       = "empty"
	placeholderBranch = "placeholder"
	loadingBranch     = "loading"
	errorBranch       = "error"
	letOpen           = "@let"
)

var (
	elseIfName       = regexp.MustCompile(`^else[\t\v\f \x{a0}]+if`)
	defaultNeverName = regexp.MustCompile(`^default[\t\v\f \x{a0}]+never`)
)

func angularBlockKinds() []blockKind {
	return []blockKind{
		{
			name: ifBlock,
			branches: []branchKind{
				{name: elseIfBranch},
				{name: elseBranch, last: true},
			},
		},
		{name: forBlock, branches: []branchKind{{name: emptyBranch, unique: true}}},
		{name: switchBlock},
		{name: caseBlock},
		{name: defaultBlock},
		{name: neverBlock, void: true},
		{name: deferBlock, branches: []branchKind{
			{name: placeholderBranch, unique: true},
			{name: loadingBranch, unique: true},
			{name: errorBranch, unique: true},
		}},
		{name: boundaryBlock, branches: []branchKind{{name: errorBranch}}},
		{name: contentBlock},
		{name: letBlock, void: true},
	}
}

type adjacentBranches struct {
	awaiting *Block
	held     []token
	cases    map[*Block]*switchCases
}

type switchCases struct {
	read    int
	last    *Block
	defined bool
	ended   bool
}

func angularBlockSyntax() *blockSyntax {
	branches := &adjacentBranches{}

	return &blockSyntax{
		opens:  opensAngularBlock,
		breaks: breaksAngularText,
		read:   angularBlockToken,
		check:  branches.check,
		add:    branches.add,
		awaits: branches.awaits,
		hold:   branches.hold,
		settle: branches.settle,
		kinds:  angularBlockKinds(),
	}
}

func angularBlockNames() []string {
	return []string{
		"@if", "@else", "@for", "@switch", "@case", "@default", "@empty", "@defer",
		"@placeholder", "@loading", "@boundary", "@error", "@content",
	}
}

func opensAngularBlock(b *builder) bool {
	switch b.peek(0) {
	case '@':
		return angularBlockAhead(b, b.pos) ||
			strings.HasPrefix(b.source[b.pos:], letOpen)
	case '}':
		return true
	case '{':
		return b.peek(1) != '{'
	default:
		return false
	}
}

func breaksAngularText(b *builder) bool {
	return (!b.isolated || b.peek(0) != '@') && opensAngularBlock(b)
}

func angularBlockAhead(b *builder, offset int) bool {
	rest := b.source[offset:]

	return slices.ContainsFunc(angularBlockNames(), func(name string) bool {
		return strings.HasPrefix(rest, name)
	})
}

func isAngularSpace(character rune) bool {
	return '\t' <= character && character <= ' ' || character == '\u00a0'
}

func quoteEnd(text string, open int) int {
	for index := open + 1; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case text[open]:
			return index
		default:
		}
	}

	return len(text)
}

func angularBlockToken(b *builder) token {
	start := b.pos

	switch {
	case b.peek(0) == '}':
		b.pos++

		return token{
			Span: Span{start, b.pos},
			kind: tokenBlock,
			block: &blockTag{
				role:     blockEnd,
				nameSpan: Span{start, start},
			},
		}
	case b.peek(0) == '{':
		return icuToken(b)
	case strings.HasPrefix(b.source[b.pos:], letOpen):
		return letToken(b)
	default:
		return angularBlockTag(b)
	}
}

func angularBlockTag(b *builder) token {
	start := b.pos
	tag := &blockTag{role: blockOpen}
	next := angularBlockName(b, tag, start+len("@"))
	end := tag.nameSpan.End
	tag.header = Span{end, end}

	if b.byteAt(next) == '(' {
		closed, ok := angularParameters(b, tag, next+len("("))
		if !ok {
			b.report(start, len(b.source), ErrEOFInExpression)

			return incompleteTag(b, tag, start, len(b.source))
		}

		end = closed
		next = b.afterSpace(end, isAngularSpace)
	}

	if !angularBody(b, tag, end, next) {
		b.report(start, end, ErrInvalidBlockTag)

		return incompleteTag(b, tag, start, end)
	}

	if b.declaresBranch(tag.name) && !brokenName(b, tag) {
		tag.role = blockBranch
	}

	return token{Span: Span{start, b.pos}, kind: tokenBlock, block: tag}
}

func angularBody(b *builder, tag *blockTag, end, next int) bool {
	switch {
	case tag.name == neverBlock && b.byteAt(next) == ';':
		tag.void = true
		b.pos = next + len(";")
	case b.byteAt(next) == '{':
		b.pos = next + len("{")
	case (tag.name == caseBlock || tag.name == defaultBlock) && angularBlockAhead(b, next):
		tag.void = true
		b.pos = end
	default:
		return false
	}

	return true
}

func incompleteTag(b *builder, tag *blockTag, start, end int) token {
	tag.void, tag.incomplete = true, true
	b.pos = end

	return token{Span: Span{start, end}, kind: tokenBlock, block: tag}
}

func angularBlockName(b *builder, tag *blockTag, start int) int {
	end, named := start, false

	for end < len(b.source) {
		width := b.spaceWidth(end, isAngularSpace)

		switch {
		case width > 0 && named:
			end += width
		case width == 0 && (isAlphanumeric(b.source[end]) || b.source[end] == '_'):
			named = true
			end++
		default:
			return nameBlock(b, tag, start, end)
		}
	}

	return nameBlock(b, tag, start, end)
}

func nameBlock(b *builder, tag *blockTag, start, end int) int {
	written := strings.TrimRightFunc(b.source[start:end], jsscan.IsSpace)
	tag.name = strings.Join(strings.Fields(written), " ")
	tag.nameSpan = Span{start, start + len(written)}

	if prefix := elseIfName.FindString(written); prefix != "" {
		tag.name, tag.nameSpan.End = elseIfBranch, start+len(prefix)
	}

	if prefix := defaultNeverName.FindString(written); prefix != "" {
		tag.name, tag.nameSpan.End = neverBlock, start+len(prefix)
	}

	return end
}

func brokenName(b *builder, tag *blockTag) bool {
	return strings.ContainsAny(b.slice(tag.nameSpan), "\r\n")
}

func skipParameterSpace(b *builder, offset int) int {
	for offset < len(b.source) &&
		(b.spaceWidth(offset, isAngularSpace) > 0 || b.source[offset] == ';') {
		offset += max(1, b.spaceWidth(offset, isAngularSpace))
	}

	return offset
}

func angularParameters(b *builder, tag *blockTag, start int) (int, bool) {
	offset := skipParameterSpace(b, start)

	for offset < len(b.source) && b.source[offset] != ')' {
		offset = skipParameterSpace(b, parameterEnd(b, offset))
	}

	if offset >= len(b.source) {
		return len(b.source), false
	}

	header := b.trimmed(Span{start, offset}, isAngularSpace)
	if header.Start < header.End {
		tag.header = header
	}

	return offset + len(")"), true
}

func parameterEnd(b *builder, offset int) int {
	quote, depth := byte(0), 0

	for ; offset < len(b.source); offset++ {
		switch character := b.source[offset]; {
		case character == '\\':
			offset++
		case quote != 0 || strings.IndexByte(angularQuotes, character) >= 0:
			quote = toggledQuote(quote, character)
		case character == ';':
			return offset
		default:
			if depth += depthStep(character, '(', ')'); depth < 0 {
				return offset
			}
		}
	}

	return offset
}

func depthStep(character, opening, closing byte) int {
	switch character {
	case opening:
		return 1
	case closing:
		return -1
	default:
		return 0
	}
}

func toggledQuote(quote, character byte) byte {
	switch quote {
	case 0:
		return character
	case character:
		return 0
	default:
		return quote
	}
}

func letToken(b *builder) token {
	start := b.pos
	offset := start + len(letOpen)
	tag := &blockTag{
		role:     blockOpen,
		void:     true,
		name:     letBlock,
		nameSpan: Span{start + len("@"), offset},
		header:   Span{offset, offset},
	}

	if b.spaceWidth(offset, isAngularSpace) == 0 {
		return incompleteLet(b, tag, start, offset)
	}

	name := b.afterSpace(offset, isAngularSpace)

	offset = b.afterSpace(letNameEnd(b, name), isAngularSpace)
	if b.byteAt(offset) != '=' {
		return incompleteLet(b, tag, start, offset)
	}

	value := b.afterSpace(offset+len("="), isAngularLineSpace)

	offset = letValueEnd(b, value)
	if b.byteAt(offset) != ';' {
		return incompleteLet(b, tag, start, offset)
	}

	tag.header = b.trimmed(Span{name, offset}, isAngularSpace)
	b.pos = offset + len(";")

	return token{Span: Span{start, b.pos}, kind: tokenBlock, block: tag}
}

func incompleteLet(b *builder, tag *blockTag, start, end int) token {
	b.report(start, end, ErrInvalidBlockTag)

	return incompleteTag(b, tag, start, end)
}

func letNameEnd(b *builder, start int) int {
	offset := start
	for offset < len(b.source) && (isLetter(b.source[offset]) || b.source[offset] == '$' ||
		b.source[offset] == '_' || offset > start && isDigit(b.source[offset])) {
		offset++
	}

	return offset
}

func isAngularLineSpace(character rune) bool {
	return character != '\n' && character != '\r' && isAngularSpace(character)
}

func letValueEnd(b *builder, offset int) int {
	for offset < len(b.source) && b.source[offset] != ';' {
		if quote := b.source[offset]; strings.IndexByte(angularQuotes, quote) >= 0 {
			offset = quoteEnd(b.source, offset)
		}

		offset++
	}

	return min(offset, len(b.source))
}

func icuToken(b *builder) token {
	start := b.pos
	branch, void := icuMessage(b, start)
	b.pos = branch.End
	message := &Block{
		Span:     branch.Span,
		Name:     branch.Name,
		Void:     void,
		Branches: []Branch{branch},
	}

	return token{
		Span:  message.Span,
		kind:  tokenBlock,
		block: &blockTag{role: blockOpen, built: message},
	}
}

func icuMessage(b *builder, start int) (Branch, bool) {
	end := len(b.source)
	branch := Branch{
		Span:     Span{start, end},
		NameSpan: Span{end, end},
		OpenEnd:  end,
	}

	switchEnd := strings.IndexByte(b.source[start:], ',')
	if switchEnd < 0 {
		branch.Header = b.header(Span{start + len("{"), end}, isAngularSpace)
		b.report(start, end, ErrInvalidBlockTag)

		return branch, true
	}

	switchEnd += start
	typeStart := b.afterSpace(switchEnd+len(","), isAngularSpace)

	typeEnd := strings.IndexByte(b.source[typeStart:], ',')
	if typeEnd < 0 {
		typeEnd = end - typeStart
	}

	typeName := Span{typeStart, typeStart + typeEnd}
	branch.NameSpan = b.trimmed(typeName, isAngularSpace)
	branch.Name = strings.Join(strings.Fields(b.slice(branch.NameSpan)), " ")

	branch.Header = b.trimmed(Span{start + len("{"), switchEnd}, isAngularSpace)
	if branch.Header.Start == branch.Header.End {
		branch.Header = Span{branch.NameSpan.End, branch.NameSpan.End}
	}

	if typeStart+typeEnd == end {
		b.report(start, end, ErrInvalidBlockTag)

		return branch, true
	}

	branch.OpenEnd = typeStart + typeEnd + len(",")
	branch.End = icuCases(b, &branch)

	return branch, false
}

func icuCases(b *builder, message *Branch) int {
	for offset := message.OpenEnd; ; {
		offset = b.afterSpace(offset, isAngularSpace)

		switch {
		case offset >= len(b.source):
			b.report(message.Start, message.OpenEnd, ErrMissingEndTag)

			return len(b.source)
		case b.source[offset] == '}':
			message.EndTag = &Span{offset, offset + len("}")}

			return message.EndTag.End
		case breaksICU(b, offset):
			b.report(offset, offset+1, ErrInvalidBlockTag)

			return offset
		default:
		}

		open := strings.IndexByte(b.source[offset:], '{')
		if open < 0 {
			b.report(offset, len(b.source), ErrInvalidBlockTag)

			return len(b.source)
		}

		icuCase, ok := icuCase(b, Span{offset, offset + open})
		if !ok {
			return len(b.source)
		}

		message.Children = append(message.Children, icuCase)
		offset = icuCase.End
	}
}

func breaksICU(b *builder, offset int) bool {
	switch b.source[offset] {
	case '<':
		return true
	case '{':
		return b.byteAt(offset+1) != '{'
	default:
		return strings.HasPrefix(b.source[offset:], letOpen) ||
			angularBlockAhead(b, offset)
	}
}

func icuCase(b *builder, value Span) (*Block, bool) {
	name := b.trimmed(value, jsscan.IsSpace)
	branch := Branch{
		Span:     Span{value.Start, len(b.source)},
		Name:     strings.Join(strings.Fields(b.slice(name)), " "),
		NameSpan: name,
		Header:   Span{name.End, name.End},
		OpenEnd:  value.End + len("{"),
	}

	children, ok := b.nested(value.Start, true, func() {
		readCase(b, &branch)
	})
	if !ok {
		return nil, false
	}

	branch.Children = children

	return &Block{Span: branch.Span, Name: branch.Name, Branches: []Branch{branch}}, true
}

func readCase(b *builder, branch *Branch) {
	b.pos = b.afterSpace(branch.OpenEnd, isAngularSpace)
	if b.pos > branch.OpenEnd {
		b.appendChild(
			&Text{
				Span: Span{branch.OpenEnd, b.pos},
				Text: b.source[branch.OpenEnd:b.pos],
			},
		)
	}

	for {
		next := b.next(b.mode())

		switch {
		case next.kind == tokenEOF:
			b.finish()
			b.report(branch.Start, branch.OpenEnd, ErrMissingEndTag)

			return
		case next.kind == tokenBlock && next.block.role == blockEnd:
			branch.EndTag = &Span{next.Start, next.End}
			branch.End = next.End
			b.popInside(-1, *branch.EndTag)

			return
		default:
			b.add(&next)
		}
	}
}

func (a *adjacentBranches) check(b *builder, tag *blockTag, span Span) {
	if tag.role == blockEnd {
		return
	}

	tag.checked = true
	tag.lenient = tag.incomplete || unchecked(b)
	checked := !tag.lenient

	if tag.role == blockBranch && !a.continues(b, tag) {
		if checked {
			b.report(span.Start, span.End, ErrMisplacedBranch)
		}

		tag.role = blockOpen

		return
	}

	if checked && !misplacedAngularTag(b, tag, span) {
		a.checkPlacement(b, tag, span)
	}
}

func (a *adjacentBranches) continues(b *builder, tag *blockTag) bool {
	return a.awaits(b) && b.kindOf(a.awaiting.Name).branch(tag.name) >= 0
}

func (a *adjacentBranches) add(b *builder, tag *blockTag, span Span) bool {
	switch {
	case tag.built != nil:
		b.checkContent(span)
		b.appendChild(tag.built)

		return true
	case tag.role == blockEnd:
		a.closeBranch(b, span)

		return true
	case tag.role == blockBranch:
		tag.leading = a.leading()
		a.awaiting = nil

		return false
	default:
		return false
	}
}

func (a *adjacentBranches) closeBranch(b *builder, span Span) {
	index := b.stack.innermostBlock()
	if index < 0 {
		b.report(span.Start, span.End, ErrEndTagWithoutOpenBlock)

		return
	}

	b.popInside(index, span)

	endTag := span
	block := b.stack.top().block

	if kind := b.kindOf(block.Name); kind == nil || len(kind.branches) == 0 {
		b.pop(span.End, &endTag)

		return
	}

	closeBlock(block, span.End, &endTag)
	a.awaiting = block
}

func (a *adjacentBranches) awaits(b *builder) bool {
	top := b.stack.top()

	return a.awaiting != nil && top != nil && a.awaiting == top.block
}

func (a *adjacentBranches) hold(b *builder, next *token) bool {
	switch {
	case next.kind == tokenComment || next.kind == tokenText && isBlank(next.text):
		a.held = append(a.held, *next)

		return true
	case next.kind == tokenBlock && next.block.role == blockBranch &&
		b.kindOf(a.awaiting.Name).branch(next.block.name) >= 0:
		return false
	default:
		a.settle(b)

		return false
	}
}

func (a *adjacentBranches) settle(b *builder) bool {
	if !a.awaits(b) {
		return false
	}

	last := a.awaiting.Branches[len(a.awaiting.Branches)-1]
	b.pop(last.End, last.EndTag)

	held := a.held
	a.awaiting = nil

	for index := range held {
		b.add(&held[index])
	}

	a.held = held[:0]

	return true
}

func (a *adjacentBranches) leading() []Node {
	if len(a.held) == 0 {
		return nil
	}

	nodes := make([]Node, 0, len(a.held))

	for index := range a.held {
		held := &a.held[index]
		if held.kind == tokenComment {
			nodes = append(nodes, &Comment{Span: held.Span})

			continue
		}

		nodes = append(nodes, &Text{Span: held.Span, Text: held.text})
	}

	a.held = a.held[:0]

	return nodes
}

func (a *adjacentBranches) checkPlacement(b *builder, tag *blockTag, at Span) {
	switch {
	case tag.name == caseBlock || tag.name == defaultBlock || tag.name == neverBlock:
		a.checkCase(b, tag, at)
	case inSwitch(b) && tag.role == blockOpen:
		b.report(at.Start, at.End, ErrUnexpectedContent)
	default:
	}
}

func misplacedAngularTag(b *builder, tag *blockTag, at Span) bool {
	switch {
	case tag.role == blockOpen && tag.built == nil && !knowsAngularBlock(b, tag):
		b.report(at.Start, at.End, ErrUnknownBlock)
	case tag.name == neverBlock && !tag.void:
		b.report(at.Start, at.End, ErrInvalidBlockTag)
	default:
		return false
	}

	return true
}

func knowsAngularBlock(b *builder, tag *blockTag) bool {
	return b.kindOf(tag.name) != nil && !brokenName(b, tag)
}

func (a *adjacentBranches) checkCase(b *builder, tag *blockTag, span Span) {
	if !inSwitch(b) {
		b.report(span.Start, span.End, ErrMisplacedBlock)

		return
	}

	cases := a.casesOf(b.stack.top().block)

	if cases.ended || tag.name != caseBlock && cases.defined {
		b.report(span.Start, span.End, ErrDuplicateBranch)
	}

	if tag.name == neverBlock && cases.last != nil && cases.last.Void &&
		cases.last.Name != neverBlock {
		b.report(span.Start, span.End, ErrInvalidBlockTag)
	}
}

func (a *adjacentBranches) casesOf(parent *Block) *switchCases {
	if a.cases == nil {
		a.cases = map[*Block]*switchCases{}
	}

	cases := a.cases[parent]
	if cases == nil {
		cases = &switchCases{}
		a.cases[parent] = cases
	}

	children := parent.Branches[0].Children
	for _, child := range children[cases.read:] {
		if block, ok := child.(*Block); ok {
			cases.last = block
			cases.ended = cases.ended || block.Name == neverBlock
			cases.defined = cases.defined || cases.ended || block.Name == defaultBlock
		}
	}

	cases.read = len(children)

	return cases
}
