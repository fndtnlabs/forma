package forma

import (
	"regexp"
	"slices"
	"strings"

	"github.com/fndtnlabs/forma/internal/jsscan"
)

const (
	ifBlock           = "if"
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
	awaiting *frame
	held     []token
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

func opensAngularBlock(parser *builder) bool {
	switch parser.peek(0) {
	case '@':
		return angularBlockAhead(parser, parser.pos) ||
			strings.HasPrefix(parser.source[parser.pos:], letOpen)
	case '}':
		return true
	case '{':
		return parser.peek(1) != '{'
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

func angularBlockToken(parser *builder) token {
	start := parser.pos

	switch {
	case parser.peek(0) == '}':
		parser.pos++

		return token{
			Span: Span{start, parser.pos},
			kind: tokenBlock,
			block: &blockTag{
				role:     blockEnd,
				nameSpan: Span{start, start},
			},
		}
	case parser.peek(0) == '{':
		return icuToken(parser)
	case strings.HasPrefix(parser.source[parser.pos:], letOpen):
		return letToken(parser)
	default:
		return angularBlockTag(parser)
	}
}

func angularBlockTag(parser *builder) token {
	start := parser.pos
	tag := &blockTag{role: blockOpen}
	next := angularBlockName(parser, tag, start+len("@"))
	end := tag.nameSpan.End
	tag.header = Span{end, end}

	if parser.byteAt(next) == '(' {
		closed, ok := angularParameters(parser, tag, next+len("("))
		if !ok {
			parser.report(start, len(parser.source), ErrEOFInExpression)

			return incompleteTag(parser, tag, start, len(parser.source))
		}

		end = closed
		next = parser.afterSpace(end, isAngularSpace)
	}

	if !angularBody(parser, tag, end, next) {
		parser.report(start, end, ErrInvalidBlockTag)

		return incompleteTag(parser, tag, start, end)
	}

	if parser.declaresBranch(tag.name) && !brokenName(parser, tag) {
		tag.role = blockBranch
	}

	return token{Span: Span{start, parser.pos}, kind: tokenBlock, block: tag}
}

func angularBody(parser *builder, tag *blockTag, end, next int) bool {
	switch {
	case tag.name == neverBlock && parser.byteAt(next) == ';':
		tag.void = true
		parser.pos = next + len(";")
	case parser.byteAt(next) == '{':
		parser.pos = next + len("{")
	case (tag.name == caseBlock || tag.name == defaultBlock) && angularBlockAhead(parser, next):
		tag.void = true
		parser.pos = end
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

func angularBlockName(parser *builder, tag *blockTag, start int) int {
	end, named := start, false

	for end < len(parser.source) {
		width := parser.spaceWidth(end, isAngularSpace)

		switch {
		case width > 0 && named:
			end += width
		case width == 0 && (isAlphanumeric(parser.source[end]) || parser.source[end] == '_'):
			named = true
			end++
		default:
			return nameBlock(parser, tag, start, end)
		}
	}

	return nameBlock(parser, tag, start, end)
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

func angularParameters(parser *builder, tag *blockTag, start int) (int, bool) {
	offset := skipParameterSpace(parser, start)

	for offset < len(parser.source) && parser.source[offset] != ')' {
		offset = skipParameterSpace(parser, parameterEnd(parser, offset))
	}

	if offset >= len(parser.source) {
		return len(parser.source), false
	}

	header := parser.trimmed(Span{start, offset}, isAngularSpace)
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

func letToken(parser *builder) token {
	start := parser.pos
	offset := start + len(letOpen)
	tag := &blockTag{
		role:     blockOpen,
		void:     true,
		name:     letBlock,
		nameSpan: Span{start + len("@"), offset},
		header:   Span{offset, offset},
	}

	if parser.spaceWidth(offset, isAngularSpace) == 0 {
		return incompleteLet(parser, tag, start, offset)
	}

	name := parser.afterSpace(offset, isAngularSpace)

	offset = parser.afterSpace(letNameEnd(parser, name), isAngularSpace)
	if parser.byteAt(offset) != '=' {
		return incompleteLet(parser, tag, start, offset)
	}

	value := parser.afterSpace(offset+len("="), isAngularLineSpace)

	offset = letValueEnd(parser, value)
	if parser.byteAt(offset) != ';' {
		return incompleteLet(parser, tag, start, offset)
	}

	tag.header = parser.trimmed(Span{name, offset}, isAngularSpace)
	parser.pos = offset + len(";")

	return token{Span: Span{start, parser.pos}, kind: tokenBlock, block: tag}
}

func incompleteLet(b *builder, tag *blockTag, start, end int) token {
	b.report(start, end, ErrInvalidBlockTag)

	return incompleteTag(b, tag, start, end)
}

func letNameEnd(b *builder, start int) int {
	offset := start
	for offset < len(b.source) && (isAlpha(b.source[offset]) || b.source[offset] == '$' ||
		b.source[offset] == '_' || offset > start && isDigit(b.source[offset])) {
		offset++
	}

	return offset
}

func isAngularLineSpace(character rune) bool {
	return character != '\n' && character != '\r' && isAngularSpace(character)
}

func letValueEnd(parser *builder, offset int) int {
	for offset < len(parser.source) && parser.source[offset] != ';' {
		if quote := parser.source[offset]; strings.IndexByte(angularQuotes, quote) >= 0 {
			offset = quoteEnd(parser.source, offset)
		}

		offset++
	}

	return min(offset, len(parser.source))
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

func icuMessage(parser *builder, start int) (Branch, bool) {
	end := len(parser.source)
	branch := Branch{
		Span:     Span{start, end},
		NameSpan: Span{end, end},
		OpenEnd:  end,
	}

	switchEnd := strings.IndexByte(parser.source[start:], ',')
	if switchEnd < 0 {
		branch.Header = parser.header(Span{start + len("{"), end}, isAngularSpace)
		parser.report(start, end, ErrInvalidBlockTag)

		return branch, true
	}

	switchEnd += start
	typeStart := parser.afterSpace(switchEnd+len(","), isAngularSpace)

	typeEnd := strings.IndexByte(parser.source[typeStart:], ',')
	if typeEnd < 0 {
		typeEnd = end - typeStart
	}

	typeName := Span{typeStart, typeStart + typeEnd}
	branch.NameSpan = parser.trimmed(typeName, isAngularSpace)
	branch.Name = strings.Join(strings.Fields(parser.slice(branch.NameSpan)), " ")

	branch.Header = parser.trimmed(Span{start + len("{"), switchEnd}, isAngularSpace)
	if branch.Header.Start == branch.Header.End {
		branch.Header = Span{branch.NameSpan.End, branch.NameSpan.End}
	}

	if typeStart+typeEnd == end {
		parser.report(start, end, ErrInvalidBlockTag)

		return branch, true
	}

	branch.OpenEnd = typeStart + typeEnd + len(",")
	branch.End = icuCases(parser, &branch)

	return branch, false
}

func icuCases(parser *builder, message *Branch) int {
	for offset := message.OpenEnd; ; {
		offset = parser.afterSpace(offset, isAngularSpace)

		switch {
		case offset >= len(parser.source):
			parser.report(message.Start, message.OpenEnd, ErrMissingEndTag)

			return len(parser.source)
		case parser.source[offset] == '}':
			message.EndTag = &Span{offset, offset + len("}")}

			return message.EndTag.End
		case breaksICU(parser, offset):
			parser.report(offset, offset+1, ErrInvalidBlockTag)

			return offset
		default:
		}

		open := strings.IndexByte(parser.source[offset:], '{')
		if open < 0 {
			parser.report(offset, len(parser.source), ErrInvalidBlockTag)

			return len(parser.source)
		}

		icuCase, ok := icuCase(parser, Span{offset, offset + open})
		if !ok {
			return len(parser.source)
		}

		message.Children = append(message.Children, icuCase)
		offset = icuCase.End
	}
}

func breaksICU(parser *builder, offset int) bool {
	switch parser.source[offset] {
	case '<':
		return true
	case '{':
		return parser.byteAt(offset+1) != '{'
	default:
		return strings.HasPrefix(parser.source[offset:], letOpen) ||
			angularBlockAhead(parser, offset)
	}
}

func icuCase(parser *builder, value Span) (*Block, bool) {
	name := parser.trimmed(value, jsscan.IsSpace)
	branch := Branch{
		Span:     Span{value.Start, len(parser.source)},
		Name:     strings.Join(strings.Fields(parser.slice(name)), " "),
		NameSpan: name,
		Header:   Span{name.End, name.End},
		OpenEnd:  value.End + len("{"),
	}

	children, ok := parser.nested(value.Start, true, func() {
		readCase(parser, &branch)
	})
	if !ok {
		return nil, false
	}

	branch.Children = children

	return &Block{Span: branch.Span, Name: branch.Name, Branches: []Branch{branch}}, true
}

func readCase(parser *builder, branch *Branch) {
	parser.pos = parser.afterSpace(branch.OpenEnd, isAngularSpace)
	if parser.pos > branch.OpenEnd {
		parser.appendChild(
			&Text{
				Span: Span{branch.OpenEnd, parser.pos},
				Text: parser.source[branch.OpenEnd:parser.pos],
			},
		)
	}

	for {
		next := parser.next(parser.mode())

		switch {
		case next.kind == tokenEOF:
			parser.finish()
			parser.report(branch.Start, branch.OpenEnd, ErrMissingEndTag)

			return
		case next.kind == tokenBlock && next.block.role == blockEnd:
			branch.EndTag = &Span{next.Start, next.End}
			branch.End = next.End
			parser.popInside(-1, *branch.EndTag)

			return
		default:
			parser.add(&next)
		}
	}
}

func (branches *adjacentBranches) check(parser *builder, tag *blockTag, span Span) {
	if tag.role == blockEnd {
		return
	}

	tag.checked = true
	tag.lenient = tag.incomplete || unchecked(parser)
	checked := !tag.lenient

	if tag.role == blockBranch && !branches.continues(parser, tag) {
		if checked {
			parser.report(span.Start, span.End, ErrMisplacedBranch)
		}

		tag.role = blockOpen

		return
	}

	if checked && !misplacedAngularTag(parser, tag, span) {
		checkAngularPlacement(parser, tag, span)
	}
}

func (branches *adjacentBranches) continues(b *builder, tag *blockTag) bool {
	open := branches.awaiting

	return open != nil && open == b.top() && b.kindOf(open.block.Name).branch(tag.name) != nil
}

func (branches *adjacentBranches) add(parser *builder, tag *blockTag, span Span) bool {
	switch {
	case tag.built != nil:
		parser.checkContent(span)
		parser.appendChild(tag.built)

		return true
	case tag.role == blockEnd:
		branches.closeBranch(parser, span)

		return true
	case tag.role == blockBranch:
		tag.leading = branches.leading()
		branches.awaiting = nil

		return false
	default:
		return false
	}
}

func (branches *adjacentBranches) closeBranch(parser *builder, span Span) {
	index := parser.openBlockIndex("")
	if index < 0 {
		parser.report(span.Start, span.End, ErrEndTagWithoutOpenBlock)

		return
	}

	parser.popInside(index, span)

	endTag := span
	top := parser.top()

	if kind := parser.kindOf(top.block.Name); kind == nil || len(kind.branches) == 0 {
		parser.pop(span.End, &endTag)

		return
	}

	closeBlock(top.block, span.End, &endTag)
	branches.awaiting = top
}

func (branches *adjacentBranches) awaits(b *builder) bool {
	return branches.awaiting != nil && branches.awaiting == b.top()
}

func (branches *adjacentBranches) hold(parser *builder, next *token) bool {
	switch {
	case next.kind == tokenComment || next.kind == tokenText && isBlank(next.text):
		branches.held = append(branches.held, *next)

		return true
	case next.kind == tokenBlock && next.block.role == blockBranch &&
		parser.kindOf(branches.awaiting.block.Name).branch(next.block.name) != nil:
		return false
	default:
		branches.settle(parser)

		return false
	}
}

func (branches *adjacentBranches) settle(parser *builder) bool {
	open := branches.awaiting
	if open == nil || open != parser.top() {
		return false
	}

	last := open.block.Branches[len(open.block.Branches)-1]
	parser.pop(last.End, last.EndTag)

	held := branches.held
	branches.awaiting = nil

	for index := range held {
		parser.add(&held[index])
	}

	branches.held = held[:0]

	return true
}

func (branches *adjacentBranches) leading() []Node {
	if len(branches.held) == 0 {
		return nil
	}

	nodes := make([]Node, 0, len(branches.held))

	for index := range branches.held {
		held := &branches.held[index]
		if held.kind == tokenComment {
			nodes = append(nodes, &Comment{Span: held.Span})

			continue
		}

		nodes = append(nodes, &Text{Span: held.Span, Text: held.text})
	}

	branches.held = branches.held[:0]

	return nodes
}

func checkAngularPlacement(b *builder, tag *blockTag, at Span) {
	switch {
	case tag.name == caseBlock || tag.name == defaultBlock || tag.name == neverBlock:
		checkSwitchCase(b, tag, at)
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

func checkSwitchCase(parser *builder, tag *blockTag, span Span) {
	if !inSwitch(parser) {
		parser.report(span.Start, span.End, ErrMisplacedBlock)

		return
	}

	cases := switchCases(parser.top().block)
	ends := slices.ContainsFunc(cases, func(previous *Block) bool {
		return previous.Name == neverBlock
	})
	defaults := slices.ContainsFunc(cases, func(previous *Block) bool {
		return previous.Name == defaultBlock || previous.Name == neverBlock
	})

	if ends || tag.name != caseBlock && defaults {
		parser.report(span.Start, span.End, ErrDuplicateBranch)
	}

	if last := len(cases) - 1; tag.name == neverBlock && last >= 0 && cases[last].Void &&
		cases[last].Name != neverBlock {
		parser.report(span.Start, span.End, ErrInvalidBlockTag)
	}
}

func switchCases(parent *Block) []*Block {
	var cases []*Block

	for _, child := range parent.Branches[0].Children {
		if block, ok := child.(*Block); ok {
			cases = append(cases, block)
		}
	}

	return cases
}
