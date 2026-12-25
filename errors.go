package forma

// Error is a syntax error: its Code at its Span of the source.
type Error struct {
	Span

	Code ErrorCode
}

// ErrorCode names a syntax error. Codes that the WHATWG HTML standard defines keep its names;
// the others follow the same style.
type ErrorCode string

const (
	// ErrAbruptClosingOfEmptyComment is <!--> or <!--->.
	ErrAbruptClosingOfEmptyComment ErrorCode = "abrupt-closing-of-empty-comment"
	// ErrAbsenceOfDigitsInNumericCharacterReference is &# or &#x with no digits.
	ErrAbsenceOfDigitsInNumericCharacterReference ErrorCode = "absence-of-digits-in-numeric-character-reference"
	// ErrCDATAInHTMLContent is a CDATA section outside SVG and MathML.
	ErrCDATAInHTMLContent ErrorCode = "cdata-in-html-content"
	// ErrCharacterReferenceOutsideUnicodeRange is a numeric reference above U+10FFFF.
	ErrCharacterReferenceOutsideUnicodeRange ErrorCode = "character-reference-outside-unicode-range"
	// ErrControlCharacterReference is a numeric reference to a control character.
	ErrControlCharacterReference ErrorCode = "control-character-reference"
	// ErrDuplicateAttribute is an attribute written twice in a start tag.
	ErrDuplicateAttribute ErrorCode = "duplicate-attribute"
	// ErrEndTagWithAttributes is an end tag with attributes.
	ErrEndTagWithAttributes ErrorCode = "end-tag-with-attributes"
	// ErrEndTagWithTrailingSolidus is an end tag written as </a/>.
	ErrEndTagWithTrailingSolidus ErrorCode = "end-tag-with-trailing-solidus"
	// ErrEOFBeforeTagName is a < or </ at the end of the source.
	ErrEOFBeforeTagName ErrorCode = "eof-before-tag-name"
	// ErrEOFInCDATA is a CDATA section that the source ends inside.
	ErrEOFInCDATA ErrorCode = "eof-in-cdata"
	// ErrEOFInComment is a comment that the source ends inside.
	ErrEOFInComment ErrorCode = "eof-in-comment"
	// ErrEOFInDoctype is a doctype that the source ends inside, unless an
	// ErrInvalidCharacterSequenceAfterDoctypeName made it a bogus doctype first.
	ErrEOFInDoctype ErrorCode = "eof-in-doctype"
	// ErrEOFInTag is a tag that the source ends inside.
	ErrEOFInTag ErrorCode = "eof-in-tag"
	// ErrIncorrectlyClosedComment is a comment closed with --!>.
	ErrIncorrectlyClosedComment ErrorCode = "incorrectly-closed-comment"
	// ErrIncorrectlyOpenedComment is a markup declaration that is no comment, doctype or CDATA.
	ErrIncorrectlyOpenedComment ErrorCode = "incorrectly-opened-comment"
	// ErrInvalidCharacterSequenceAfterDoctypeName is anything but > after the doctype name.
	ErrInvalidCharacterSequenceAfterDoctypeName ErrorCode = "invalid-character-sequence-after-doctype-name"
	// ErrInvalidFirstCharacterOfTagName is a < or </ that starts no tag, or in Astro a < that
	// starts one in code but not in the HTML that Astro renders.
	ErrInvalidFirstCharacterOfTagName ErrorCode = "invalid-first-character-of-tag-name"
	// ErrMissingAttributeValue is an equals sign followed by the > that ends the tag, or in
	// Svelte and Angular by the end of the source.
	ErrMissingAttributeValue ErrorCode = "missing-attribute-value"
	// ErrMissingDoctypeName is a doctype with no name before its >.
	ErrMissingDoctypeName ErrorCode = "missing-doctype-name"
	// ErrMissingEndTagName is </>.
	ErrMissingEndTagName ErrorCode = "missing-end-tag-name"
	// ErrMissingSemicolonAfterCharacterReference is a character reference with no semicolon.
	ErrMissingSemicolonAfterCharacterReference ErrorCode = "missing-semicolon-after-character-reference"
	// ErrMissingWhitespaceBeforeDoctypeName is <!doctypehtml>.
	ErrMissingWhitespaceBeforeDoctypeName ErrorCode = "missing-whitespace-before-doctype-name"
	// ErrMissingWhitespaceBetweenAttributes is an attribute that follows another with no space.
	ErrMissingWhitespaceBetweenAttributes ErrorCode = "missing-whitespace-between-attributes"
	// ErrNestedComment is <!-- inside a comment, unless > or the end of the source follows it.
	ErrNestedComment ErrorCode = "nested-comment"
	// ErrNonVoidHTMLElementStartTagWithTrailingSolidus is an element that closes itself where
	// Dialect.SelfClosing does not let it, such as an HTML <div/>.
	ErrNonVoidHTMLElementStartTagWithTrailingSolidus ErrorCode = "non-void-html-element-start-tag-with-trailing-solidus"
	// ErrNoncharacterCharacterReference is a numeric reference to a noncharacter.
	ErrNoncharacterCharacterReference ErrorCode = "noncharacter-character-reference"
	// ErrNullCharacterReference is a numeric reference to U+0000.
	ErrNullCharacterReference ErrorCode = "null-character-reference"
	// ErrSurrogateCharacterReference is a numeric reference to a surrogate.
	ErrSurrogateCharacterReference ErrorCode = "surrogate-character-reference"
	// ErrUnexpectedCharacterInAttributeName is a quote or < in an attribute name, outside the
	// dynamic argument of a directive.
	ErrUnexpectedCharacterInAttributeName ErrorCode = "unexpected-character-in-attribute-name"
	// ErrUnexpectedCharacterInUnquotedAttributeValue is a quote, <, = or ` in an unquoted value.
	ErrUnexpectedCharacterInUnquotedAttributeValue ErrorCode = "unexpected-character-in-unquoted-attribute-value"
	// ErrUnexpectedEqualsSignBeforeAttributeName is an attribute name that starts with =.
	ErrUnexpectedEqualsSignBeforeAttributeName ErrorCode = "unexpected-equals-sign-before-attribute-name"
	// ErrUnexpectedNullCharacter is a U+0000 byte anywhere in the source.
	ErrUnexpectedNullCharacter ErrorCode = "unexpected-null-character"
	// ErrUnexpectedQuestionMarkInsteadOfTagName is <?, a processing instruction.
	ErrUnexpectedQuestionMarkInsteadOfTagName ErrorCode = "unexpected-question-mark-instead-of-tag-name"
	// ErrUnexpectedSolidusInTag is a / in a tag that neither closes it nor ends the source.
	ErrUnexpectedSolidusInTag ErrorCode = "unexpected-solidus-in-tag"
	// ErrUnknownNamedCharacterReference is &name; with a name HTML does not define. Angular also
	// rejects &; and a name that only starts with a legacy reference, such as &ampx;.
	ErrUnknownNamedCharacterReference ErrorCode = "unknown-named-character-reference"

	// ErrDuplicateBranch is a block branch written again where it may appear once, or after the
	// branch that must come last, such as a second {:else} or @else. In Angular's @switch it is
	// also a second @default and a case after @default never.
	ErrDuplicateBranch ErrorCode = "duplicate-branch"
	// ErrDuplicateElement is an element that a component may hold only once, such as a second
	// <svelte:head> or a second instance <script> at the root.
	ErrDuplicateElement ErrorCode = "duplicate-element"
	// ErrEmptyTypeArguments is a type argument list with no type after the name of an Astro
	// start tag, such as <A<>, which Astro's compiler rejects.
	ErrEmptyTypeArguments ErrorCode = "empty-type-arguments"
	// ErrEndTagWithoutOpenBlock is a block end tag, such as {/if} or Angular's }, that closes no
	// open block.
	ErrEndTagWithoutOpenBlock ErrorCode = "end-tag-without-open-block"
	// ErrEndTagWithoutOpenElement is an end tag that closes no open element.
	ErrEndTagWithoutOpenElement ErrorCode = "end-tag-without-open-element"
	// ErrEOFInExpression is an expression or block tag that the source ends inside.
	ErrEOFInExpression ErrorCode = "eof-in-expression"
	// ErrEOFInFrontmatter is frontmatter with no closing fence.
	ErrEOFInFrontmatter ErrorCode = "eof-in-frontmatter"
	// ErrInvalidAttributeName is a Svelte attribute name that starts with a digit, - or ., or
	// holds one of ^$@%&#?!|()[]{}*+~;, or an Angular attribute name that starts with a colon or
	// ends at its namespace prefix, such as :a or xlink:.
	ErrInvalidAttributeName ErrorCode = "invalid-attribute-name"
	// ErrInvalidAttributeShorthand is a Svelte {…} attribute that holds no single identifier, such
	// as {} or {a.b}.
	ErrInvalidAttributeShorthand ErrorCode = "invalid-attribute-shorthand"
	// ErrInvalidBlockTag is a block tag that its language does not allow as written: a space
	// between { and the sigil of an opening tag, {:else if} or a {:then} or {:catch} with a
	// pattern, no space after the name, code where the tag takes none or none where it needs
	// some, or Svelte's own header grammar broken: an each context, index or key, the pattern
	// after then or catch, or a snippet name and parameters. In Angular it is a block tag without
	// its {, an incomplete @let, a @default never with a body or after a bodiless @case, an ICU
	// message without the comma after its switch value or its type or without the { after a case
	// value, and a tag or block between the cases of an ICU message.
	ErrInvalidBlockTag ErrorCode = "invalid-block-tag"
	// ErrInvalidDirectiveValue is a directive whose value is text rather than one expression,
	// such as Svelte's on:click="handler".
	ErrInvalidDirectiveValue ErrorCode = "invalid-directive-value"
	// ErrInvalidTagName is an element name that Svelte does not allow, such as <my_tag> or an
	// unknown <svelte:…>, an Angular name that ends at its namespace prefix, such as <x:>, or an
	// Astro name that ends in a dot, such as <A.>.
	ErrInvalidTagName ErrorCode = "invalid-tag-name"
	// ErrInvalidUTF8InCode is a byte in JavaScript code, outside strings, templates, regular
	// expressions and comments, that is not part of a UTF-8 character.
	ErrInvalidUTF8InCode ErrorCode = "invalid-utf8-in-code"
	// ErrMisnestedEndTag is an end tag that closes an element or block whose children are still
	// open, such as the </div> of <div>{#if a}</div>, the {/if} of {#if a}<div>{/if} or the } of
	// @if (a) {<div>}.
	ErrMisnestedEndTag ErrorCode = "misnested-end-tag"
	// ErrMisplacedBlock is a block tag where its language does not allow it: in an attribute
	// value or a textarea, {@attach} outside a start tag, or Svelte's {@const} outside a block,
	// component or slotted element, and Angular's @case and @default outside a @switch.
	ErrMisplacedBlock ErrorCode = "misplaced-block"
	// ErrMisplacedBranch is a branch tag, such as {:else}, outside a block that takes it, or an
	// Angular branch tag, such as @else, that does not follow the } of a block that takes it.
	ErrMisplacedBranch ErrorCode = "misplaced-branch"
	// ErrMisplacedDoctype is a doctype after content or inside an element.
	ErrMisplacedDoctype ErrorCode = "misplaced-doctype"
	// ErrMisplacedElement is an element where Svelte does not allow it: inside an element that
	// may not hold it, such as <div> in <p> or <tr> in <table>, or one of its root-only
	// elements, such as <svelte:head>, below the root.
	ErrMisplacedElement ErrorCode = "misplaced-element"
	// ErrMissingDirectiveName is a directive with no name, such as Vue's v- or Svelte's on:.
	ErrMissingDirectiveName ErrorCode = "missing-directive-name"
	// ErrMissingDynamicArgumentEnd is a dynamic directive argument with no ], such as Vue's
	// v-bind:[key.
	ErrMissingDynamicArgumentEnd ErrorCode = "missing-dynamic-argument-end"
	// ErrMissingEndTag is an element, block, ICU message or ICU case closed without its end tag,
	// also where HTML allows leaving it out.
	ErrMissingEndTag ErrorCode = "missing-end-tag"
	// ErrMissingInterpolationEnd is an interpolation that a tag, the end of its attribute value
	// or the end tag of its textarea or title cuts short before its Close, such as Angular's
	// {{ a <b>.
	ErrMissingInterpolationEnd ErrorCode = "missing-interpolation-end"
	// ErrNestingTooDeep is markup nested in an expression, or an ICU message nested in an ICU
	// case, past 512 levels; the package reads no further.
	ErrNestingTooDeep ErrorCode = "nesting-too-deep"
	// ErrUnexpectedCloseBrace is a } that closes no JavaScript expression.
	ErrUnexpectedCloseBrace ErrorCode = "unexpected-close-brace"
	// ErrUnexpectedContent is content in an element that takes none, such as <svelte:window>, or
	// anything but @case and @default blocks, spaces and comments in Angular's @switch.
	ErrUnexpectedContent ErrorCode = "unexpected-content"
	// ErrUnknownBlock is a block tag whose name its language does not define, such as {#for} or
	// Angular's @iffy.
	ErrUnknownBlock ErrorCode = "unknown-block"
	// ErrUnquotedAttributeSequence is an unquoted attribute value of text and expressions, such
	// as Svelte's a=b{c}.
	ErrUnquotedAttributeSequence ErrorCode = "unquoted-attribute-sequence"
	// ErrVoidEndTag is an end tag for a void element.
	ErrVoidEndTag ErrorCode = "void-end-tag"

	// ErrFosterParentedContent is content in a table outside its cells, which a browser moves
	// before the table, or a form start tag there, whose content a browser moves out of the form.
	// It is reported only with Dialect.BrowserRepairs, as are the codes below.
	ErrFosterParentedContent ErrorCode = "foster-parented-content"
	// ErrIgnoredContent is a start tag or text that a browser drops: a table part such as <td>
	// outside a table, a second <html> or <body>, a misplaced <frameset> or <frame>, or content
	// in a frameset.
	ErrIgnoredContent ErrorCode = "ignored-content"
	// ErrImpliedEnd is a start tag at which a browser closes open elements, as <li> closes an
	// open li, <td> an open cell and <div> an open svg; the tree keeps them open. With
	// Dialect.ImpliedEnds, as in Svelte and Angular, it and ErrImpliedParagraphEnd are also
	// reported where a compiler closes an element without its end tag, which the tree closes
	// there too.
	ErrImpliedEnd ErrorCode = "implied-end"
	// ErrImpliedParagraphEnd is a start tag at which a browser closes an open p.
	ErrImpliedParagraphEnd ErrorCode = "implied-paragraph-end"
	// ErrMarkupInRawText is a tag or comment in an element that the dialect reads as markup
	// and a browser reads as text, such as Astro's title and textarea; noscript is exempt. It is
	// also an end tag in raw text that a browser reads as the element's end and the dialect does
	// not, such as </STYLE> in Astro's <style is:inline>.
	ErrMarkupInRawText ErrorCode = "markup-in-raw-text"
	// ErrMisplacedHeadElement is head content after the head, which a browser moves into it.
	ErrMisplacedHeadElement ErrorCode = "misplaced-head-element"
	// ErrNestedElement is an a, form, button, nobr, select or heading opened inside another.
	ErrNestedElement ErrorCode = "nested-element"
	// ErrRenamedElement is <image>, which a browser reads as <img>; the tree keeps image.
	ErrRenamedElement ErrorCode = "renamed-element"
	// ErrScriptInScriptComment is <script inside the <!-- text of a script.
	ErrScriptInScriptComment ErrorCode = "script-in-script-comment"
	// ErrTextAfterDocument is content after </body> or </html>.
	ErrTextAfterDocument ErrorCode = "text-after-document"
	// ErrTextInHead is text in the head, which a browser moves into the body.
	ErrTextInHead ErrorCode = "text-in-head"
)

// ErrorCodes returns every [ErrorCode] the parser reports, in a new slice.
func ErrorCodes() []ErrorCode {
	return []ErrorCode{
		ErrAbruptClosingOfEmptyComment,
		ErrAbsenceOfDigitsInNumericCharacterReference,
		ErrCDATAInHTMLContent,
		ErrCharacterReferenceOutsideUnicodeRange,
		ErrControlCharacterReference,
		ErrDuplicateAttribute,
		ErrEndTagWithAttributes,
		ErrEndTagWithTrailingSolidus,
		ErrEOFBeforeTagName,
		ErrEOFInCDATA,
		ErrEOFInComment,
		ErrEOFInDoctype,
		ErrEOFInTag,
		ErrIncorrectlyClosedComment,
		ErrIncorrectlyOpenedComment,
		ErrInvalidCharacterSequenceAfterDoctypeName,
		ErrInvalidFirstCharacterOfTagName,
		ErrMissingAttributeValue,
		ErrMissingDoctypeName,
		ErrMissingEndTagName,
		ErrMissingSemicolonAfterCharacterReference,
		ErrMissingWhitespaceBeforeDoctypeName,
		ErrMissingWhitespaceBetweenAttributes,
		ErrNestedComment,
		ErrNonVoidHTMLElementStartTagWithTrailingSolidus,
		ErrNoncharacterCharacterReference,
		ErrNullCharacterReference,
		ErrSurrogateCharacterReference,
		ErrUnexpectedCharacterInAttributeName,
		ErrUnexpectedCharacterInUnquotedAttributeValue,
		ErrUnexpectedEqualsSignBeforeAttributeName,
		ErrUnexpectedNullCharacter,
		ErrUnexpectedQuestionMarkInsteadOfTagName,
		ErrUnexpectedSolidusInTag,
		ErrUnknownNamedCharacterReference,
		ErrDuplicateBranch,
		ErrDuplicateElement,
		ErrEmptyTypeArguments,
		ErrEndTagWithoutOpenBlock,
		ErrEndTagWithoutOpenElement,
		ErrEOFInExpression,
		ErrEOFInFrontmatter,
		ErrInvalidAttributeName,
		ErrInvalidAttributeShorthand,
		ErrInvalidBlockTag,
		ErrInvalidDirectiveValue,
		ErrInvalidTagName,
		ErrInvalidUTF8InCode,
		ErrMisnestedEndTag,
		ErrMisplacedBlock,
		ErrMisplacedBranch,
		ErrMisplacedDoctype,
		ErrMisplacedElement,
		ErrMissingDirectiveName,
		ErrMissingDynamicArgumentEnd,
		ErrMissingEndTag,
		ErrMissingInterpolationEnd,
		ErrNestingTooDeep,
		ErrUnexpectedCloseBrace,
		ErrUnexpectedContent,
		ErrUnknownBlock,
		ErrUnquotedAttributeSequence,
		ErrVoidEndTag,
		ErrFosterParentedContent,
		ErrIgnoredContent,
		ErrImpliedEnd,
		ErrImpliedParagraphEnd,
		ErrMarkupInRawText,
		ErrMisplacedHeadElement,
		ErrNestedElement,
		ErrRenamedElement,
		ErrScriptInScriptComment,
		ErrTextAfterDocument,
		ErrTextInHead,
	}
}
