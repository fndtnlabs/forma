package forma

import (
	"html"
	"strings"
)

const escapeParities = 2

type decodedText struct {
	text     string
	starts   []int
	ends     []int
	segments []int
}

type pendingText struct {
	decoded *decodedText
	span    Span
}

type interpolating struct {
	site      referenceSite
	segmented bool
	raw       bool
}

type lexQuotes struct {
	quotes    string
	comment   string
	quote     byte
	commented bool
}

type splitQuotes struct {
	quotes  string
	quote   byte
	escapes int
}

func opensInterpolation(b *builder) bool {
	return strings.HasPrefix(b.source[b.pos:], b.expressions.interpolation.Open)
}

func (b *builder) readInterpolation(content readMode) *Expression {
	syntax := &b.expressions.interpolation
	start := b.pos
	code := start + len(syntax.Open)

	var end int
	if syntax.EndsAtTag && !content.markup {
		end = b.rawInterpolation(&content, code)
		code = min(code, end)
	} else {
		end = b.lexInterpolation(neverDone)
	}

	expression := &Expression{Span: Span{start, b.pos}, Code: Span{code, end}}

	if syntax.Decoded && !content.markup && content.references {
		b.checkReferences(expression.Code, inText)
	}

	if !syntax.Decoded && b.source[end:b.pos] != syntax.Close {
		b.reportCutShort(start, b.pos)
	}

	return expression
}

func (b *builder) lexInterpolation(done func() bool) int {
	syntax := &b.expressions.interpolation
	b.pos += len(syntax.Open)

	quotes := lexQuotes{quotes: syntax.Quotes, comment: syntax.Comment}

	for b.pos < len(b.source) && !done() {
		if syntax.EndsAtTag && b.tagStartAt(b.pos) {
			return b.pos
		}

		if quotes.quote == 0 && strings.HasPrefix(b.source[b.pos:], syntax.Close) {
			b.pos += len(syntax.Close)

			return b.pos - len(syntax.Close)
		}

		b.pos = quotes.skip(b.source, quotes.openComment(b.source, b.pos))
	}

	return b.pos
}

func neverDone() bool {
	return false
}

func (q *lexQuotes) openComment(source string, offset int) int {
	if q.quote != 0 || q.comment == "" ||
		!strings.HasPrefix(source[offset:], q.comment) {
		return offset
	}

	q.commented = true

	return offset + len(q.comment)
}

func (q *lexQuotes) skip(source string, offset int) int {
	if offset >= len(source) {
		return offset
	}

	switch character := source[offset]; {
	case character == '\\' && q.quotes != "":
		return min(offset+len("\\x"), len(source))
	case character == q.quote:
		q.quote = 0
	case !q.commented && q.quote == 0 &&
		strings.IndexByte(q.quotes, character) >= 0:
		q.quote = character
	default:
	}

	return offset + 1
}

func (b *builder) tagStartAt(offset int) bool {
	if offset+1 >= len(b.source) || b.source[offset] != '<' {
		return false
	}

	next := b.source[offset+1]

	return isLetter(next) || next == '/' || next == '!' || next == '?'
}

func (b *builder) rawInterpolation(content *readMode, code int) int {
	limit := b.rawTextEnd(content)

	end := b.interpolationEnd(b.source[:limit], code)
	if end < 0 {
		end = limit
	}

	b.pos = min(end+len(b.expressions.interpolation.Close), limit)

	return end
}

func (b *builder) rawTextEnd(content *readMode) int {
	start := b.pos
	if start < b.rawEnd {
		return b.rawEnd
	}

	for b.pos < len(b.source) && !b.rawEndAhead(content) {
		b.pos++
	}

	b.rawEnd, b.pos = b.pos, start

	return b.rawEnd
}

func (b *builder) interpolationEnd(text string, from int) int {
	syntax := &b.expressions.interpolation
	quotes := splitQuotes{quotes: syntax.Quotes}

	for index := from; index < len(text); index++ {
		if !quotes.outside(text[index]) {
			continue
		}

		rest := text[index:]
		if strings.HasPrefix(rest, syntax.Close) {
			return index
		}

		if syntax.Comment == "" || !strings.HasPrefix(rest, syntax.Comment) {
			continue
		}

		if end := strings.Index(rest, syntax.Close); end >= 0 {
			return index + end
		}

		return -1
	}

	return -1
}

func (q *splitQuotes) outside(character byte) bool {
	toggles := strings.IndexByte(q.quotes, character) >= 0 && q.escapes%escapeParities == 0
	outside := false

	switch {
	case toggles && q.quote == 0:
		q.quote = character
	case toggles && q.quote == character:
		q.quote = 0
	default:
		outside = q.quote == 0
	}

	q.escapes++
	if character != '\\' {
		q.escapes = 0
	}

	return outside
}

func (b *builder) interpolateValue(written *Attribute, value Span) {
	open := b.expressions.interpolation.Open
	raw := !b.expressions.interpolation.Decoded || b.inUndecoded()

	if !strings.Contains(b.slice(value), open) {
		written.Value = b.decode(value.Start, value.End, inAttribute)
		if raw || !strings.Contains(written.Value, open) {
			return
		}

		written.Value = ""
	} else {
		b.checkInterpolatedValue(value)
	}

	settleValue(written, b.interpolatedNodes(value, interpolating{site: inAttribute, raw: raw}))
}

func (b *builder) decodesNothingWithin(element *Element) bool {
	return b.rules.undecodedWithin != nil && b.rules.undecodedWithin(element)
}

func (b *builder) checkInterpolatedValue(value Span) {
	syntax := &b.expressions.interpolation
	text := value.Start

	site := inAttribute
	if syntax.Decoded {
		site = inText
	}

	for text < value.End {
		open := strings.Index(b.source[text:value.End], syntax.Open)
		if open < 0 {
			break
		}

		open += text
		b.checkReferences(Span{text, open}, site)

		end := b.interpolationEnd(b.source[:value.End], open+len(syntax.Open))
		if end < 0 {
			return
		}

		text = end + len(syntax.Close)
	}

	b.checkReferences(Span{text, value.End}, site)
}

func (b *builder) checkReferences(code Span, site referenceSite) {
	for offset := code.Start; offset < code.End; {
		ampersand := strings.IndexByte(b.source[offset:code.End], '&')
		if ampersand < 0 {
			return
		}

		_, offset = b.reference(offset+ampersand, code.End, site)
	}
}

func (b *builder) settleInterpolations() {
	b.roots = b.interpolateRuns(b.roots, interpolating{})
}

func (b *builder) interpolateRuns(nodes []Node, context interpolating) []Node {
	var settled []Node

	for index := 0; index < len(nodes); {
		run := runEnd(nodes, index)

		if !textual(nodes[index]) || b.interpolated(nodes[index:run], context) {
			b.interpolateWithin(nodes[index], context.raw)

			if settled != nil {
				settled = append(settled, nodes[index:run]...)
			}

			index = run

			continue
		}

		if settled == nil {
			settled = append(make([]Node, 0, len(nodes)), nodes[:index]...)
		}

		span := Span{nodes[index].Bounds().Start, nodes[run-1].Bounds().End}
		settled = append(settled, b.interpolatedNodes(span, context)...)
		index = run
	}

	if settled == nil {
		return nodes
	}

	return settled
}

func runEnd(nodes []Node, start int) int {
	end := start + 1
	for end < len(nodes) && textual(nodes[end-1]) && textual(nodes[end]) &&
		nodes[end-1].Bounds().End == nodes[end].Bounds().Start {
		end++
	}

	return end
}

func textual(node Node) bool {
	switch node.(type) {
	case *Text, *Expression:
		return true
	default:
		return false
	}
}

func (b *builder) interpolated(run []Node, context interpolating) bool {
	for _, node := range run {
		span := node.Bounds()
		if !context.raw && strings.IndexByte(b.slice(span), '&') >= 0 {
			return false
		}

		if expression, ok := node.(*Expression); ok &&
			b.source[expression.Code.End:expression.End] != b.expressions.interpolation.Close {
			return false
		}
	}

	return true
}

func (b *builder) interpolateWithin(node Node, raw bool) {
	switch current := node.(type) {
	case *Element:
		if b.verbatimElements[current] ||
			current.Content != Normal && current.Content != EscapableRawText {
			return
		}

		current.Children = b.interpolateRuns(current.Children, interpolating{
			segmented: current.Content == EscapableRawText,
			raw:       raw || b.decodesNothingWithin(current),
		})
	case *Block:
		for index := range current.Branches {
			branch := &current.Branches[index]
			branch.Children = b.interpolateRuns(branch.Children, interpolating{raw: raw})
		}
	default:
	}
}

func (b *builder) interpolatedNodes(span Span, context interpolating) []Node {
	syntax := &b.expressions.interpolation
	decoded := b.decodedText(span, context)

	var nodes []Node

	unclosed := unclosedInterpolations{syntax: syntax, text: b.source[:span.End], from: span.Start}
	pending := pendingText{decoded: &decoded, span: Span{-1, -1}}
	flush := func() {
		if pending.span.Start >= 0 {
			nodes = append(nodes, &Text{
				Span: pending.span,
				Text: b.decodeQuietly(pending.span, context.site),
			})
		}

		pending.span = Span{-1, -1}
	}

	from := 0

	for _, segment := range decoded.segments {
		piece := decoded.text[:segment]

		for from < segment {
			found, ok := b.nextInterpolation(&decoded, piece, from, &unclosed)
			if !ok {
				break
			}

			code := found.Start + len(syntax.Open)

			pending.add(from, found.Start)
			flush()

			closing := found.End + len(syntax.Close)
			nodes = append(nodes, &Expression{
				Span: Span{decoded.starts[found.Start], decoded.ends[closing-1]},
				Code: Span{decoded.ends[code-1], decoded.starts[found.End]},
			})
			from = closing
		}

		pending.add(from, segment)
		from = segment
	}

	flush()

	return nodes
}

func (b *builder) nextInterpolation(
	decoded *decodedText,
	piece string,
	from int,
	unclosed *unclosedInterpolations,
) (Span, bool) {
	syntax := &b.expressions.interpolation

	open := strings.Index(piece[from:], syntax.Open)
	if open < 0 {
		return Span{}, false
	}

	open += from

	end := b.interpolationEnd(piece, open+len(syntax.Open))
	if end < 0 {
		b.reportUnclosedInterpolation(decoded.starts[open], unclosed)

		return Span{}, false
	}

	return Span{open, end}, true
}

func (p *pendingText) add(from, until int) {
	if from >= until {
		return
	}

	if p.span.Start < 0 {
		p.span.Start = p.decoded.starts[from]
	}

	p.span.End = p.decoded.ends[until-1]
}

func (b *builder) decodedText(span Span, context interpolating) decodedText {
	var text strings.Builder

	decoded := decodedText{
		starts: make([]int, 0, span.End-span.Start),
		ends:   make([]int, 0, span.End-span.Start),
	}

	for offset := span.Start; offset < span.End; {
		value, next, referenced := b.decodedAt(offset, span.End, context)

		if context.segmented && b.source[offset] == '&' && !referenced {
			decoded.segments = append(decoded.segments, text.Len())
		}

		text.WriteString(value)

		for range len(value) {
			decoded.starts = append(decoded.starts, offset)
			decoded.ends = append(decoded.ends, next)
		}

		if context.segmented && b.source[offset] == '&' {
			decoded.segments = append(decoded.segments, text.Len())
		}

		offset = next
	}

	decoded.text = text.String()
	decoded.segments = append(decoded.segments, len(decoded.text))

	return decoded
}

func (b *builder) decodedAt(offset, end int, context interpolating) (string, int, bool) {
	if b.source[offset] != '&' || context.raw {
		return b.source[offset : offset+1], offset + 1, false
	}

	return b.terminatedReferenceAt(offset, end)
}

func (b *builder) terminatedReferenceAt(start, end int) (string, int, bool) {
	nameEnd := b.scanWhile(start+len("&"), end, func(character byte) bool {
		return isAlphanumeric(character) || character == '#'
	})
	if nameEnd == start+len("&") || nameEnd >= end || b.source[nameEnd] != ';' {
		return "&", start + len("&"), false
	}

	reference := b.source[start : nameEnd+len(";")]
	name := reference[len("&"):]

	value, ok := b.rules.entities[name]
	if !ok && b.source[start+len("&")] == '#' {
		value, ok = html.UnescapeString(reference), b.validNumber(start, nameEnd)
	} else if !ok {
		value, ok = namedReference(name)
	}

	if !ok {
		return "&", start + len("&"), false
	}

	return value, start + len(reference), true
}

func (b *builder) validNumber(start, end int) bool {
	digits, valid := start+len("&#"), isDigit
	if digits < end && (b.source[digits] == 'x' || b.source[digits] == 'X') {
		digits, valid = digits+1, isHexDigit
	}

	return digits < end && b.scanWhile(digits, end, valid) == end
}

func (b *builder) decodeQuietly(span Span, site referenceSite) string {
	reported := len(b.errors)
	text := b.decode(span.Start, span.End, site)
	b.errors = b.errors[:reported]

	return text
}

func (b *builder) reportUnclosedInterpolation(start int, unclosed *unclosedInterpolations) {
	open := unclosed.syntax.Open
	if strings.HasPrefix(unclosed.text[start:], open) && unclosed.has(start+len(open)) {
		b.reportCutShort(start, len(unclosed.text))
	}
}

type unclosedInterpolations struct {
	syntax *Interpolation
	text   string
	from   int
	closes []bool
}

func (u *unclosedInterpolations) has(code int) bool {
	if u.closes == nil {
		u.closes = make([]bool, len(u.text)-u.from+1)
		u.settle()
	}

	return !u.closes[code-u.from]
}

func (u *unclosedInterpolations) settle() {
	states := escapeParities * (len(u.syntax.Quotes) + 1)
	before, after := make([]bool, states), make([]bool, states)
	closesAhead := false

	for index := len(u.text) - 1; index >= u.from; index-- {
		closesAhead = closesAhead || strings.HasPrefix(u.text[index:], u.syntax.Close)

		for state := range before {
			before[state] = u.closesFrom(index, state, after, closesAhead)
		}

		u.closes[index-u.from] = before[0]
		before, after = after, before
	}
}

func (u *unclosedInterpolations) closesFrom(index, state int, after []bool, ahead bool) bool {
	quotes := splitQuotes{quotes: u.syntax.Quotes, escapes: state % escapeParities}
	if quote := state / escapeParities; quote > 0 {
		quotes.quote = quotes.quotes[quote-1]
	}

	outside, rest := quotes.outside(u.text[index]), u.text[index:]

	switch {
	case outside && strings.HasPrefix(rest, u.syntax.Close):
		return true
	case outside && u.syntax.Comment != "" && strings.HasPrefix(rest, u.syntax.Comment):
		return ahead
	default:
		quote := strings.IndexByte(quotes.quotes, quotes.quote) + 1

		return after[escapeParities*quote+quotes.escapes%escapeParities]
	}
}

func (b *builder) reportCutShort(start, end int) {
	if end == len(b.source) {
		b.report(start, end, ErrEOFInExpression)

		return
	}

	b.report(start, end, ErrMissingInterpolationEnd)
}
