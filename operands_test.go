package forma_test

import (
	"testing"

	"github.com/fndtnlabs/forma"
)

func TestExpressionEnds(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		code string
	}{
		{"object divided", "{} / a"},
		{"object compared", "{} < a"},
		{"object divided in a branch", "a ? {} / b : c"},
		{"object divided in a template", "`${{} / a}`"},
		{"class expression", "class extends f({}) {} / a"},
		{"function expression", "function () {} / a"},
		{"markup", "a = <b/> / c"},
		{"property named as a keyword", "a.class / b"},
		{"variable named as an operator", "of / a"},
		{"variable named as a type operator", "keyof / a"},
		{"object type after a type operator", "a as keyof {} / b"},
		{"type parameters of a function", "function <T>() {} / a"},
		{"type parameters of a generator", "function* <T>() {} / a"},
		{"type parameters of a class", "class <T> {} / a"},
		{"type parameters after a contextual name", "function of<T>() {} / a"},
		{"type arguments of an optional call", "a?.<T>(b)"},
		{"template type", "a<`${b}}`, <T>() => c>(d)"},
		{"template type in a tag", "<A<`${b}}`>/>"},
		{"regular expression after a prefix", "++/}/.a"},
		{"markup compared after a prefix", "!<b/> < c > /}/"},
		{"method named as a keyword", "{ a: 1, delete<T>() {} } / b"},
		{"update compared", "a++ < b > /}/"},
		{"function type", "a as <T>() => b"},
		{"type with arguments compared", "a as b | c.d<e> < f"},
		{"type compared at a line start", "a as b\n< c > /}/"},
		{"operator before a regular expression", "() => { for (const a of /}/) b }"},
		{"arrow function", "() => { return () => {}\n/}/.test(a) }"},
		{"block of a condition", "() => { if (a) {} /}/.test(b) }"},
		{"class with blocks", "class { a() {} static {} } / b"},
		{"block at a line start", "() => { a\n{} /}/.test(b) }"},
		{"class declaration", "() => { class A {} /}/.test(b) }"},
		{"function declaration", "() => { async function a() {} /}/.test(b) }"},
		{"function with a return type", "() => { function a(): b {} /}/.test(c) }"},
		{"arrow function with a type parameter", "a(<b,>(c: b) => <i>it's</i>)"},
		{"arrow function with a bound type parameter", "(<const a extends b<'}'>>() => /}/)"},
		{"arrow function with defaults", "[<a = '}', b extends c = <d>() => e>() => /}/]"},
		{"element with a bound type parameter's names", "a(<b extends c>it's</b>)"},
		{"function with a generic return type", "function a(): b<c> { return /}/ } / d"},
		{"function that returns nothing", "function a(): void { throw <b>it's</b> } / c"},
		{"method with a generic return type", "{ a(): b<c> { return /}/ } }"},
		{"function with a return type in a condition", "a ? function (): b<c> { return /}/ } : d"},
		{"method named case", "class { case(): b<c> { return /}/ } }"},
		{"method that returns a function", "{ a(): () => void { throw /}/ } }"},
		{"optional method that returns nothing", "class { a?(): void { throw /}/ } }"},
		{"object compared after a comparison", "a > {} < b"},
		{"object after a void operator", "a ? (b) : void {} < c"},
		{"function type as a default", "function <a = <b>() => c>() { return /}/ } / d"},
		{"field named class", "class { a() {} class = {} / b; static class = {} / c }"},
		{"accessor named class", "{ get class() { return /}/ }, async class() { return <b>it's</b> } }"},
		{"async function in an object", "{ a: async function () { return /}/ } / b }"},
		{"static block after a field", "class { a = b\n static { throw /}/ } }"},
		{"class after a constant assertion", "() => { a as const\nclass b {}\n/}/ }"},
		{"variable named async compared", "async < a > {} < b"},
		{"async function with a function type as a default", "async <a = <b>() => c>() => /}/"},
		{"call compared", "a < b() > /}/"},
		{"tagged template compared", "a < b`` > /}/"},
		{"negative number as a type", "a<-1>(b) / c"},
		{"negated name compared", "a < -b > /}/"},
		{"generic function type", "a<<b>(c: b) => b>('}')"},
		{"signs in a mapped type", "a<{ -readonly [b in c]+?: d }>('}')"},
		{"static block", "class { static { throw /}/ } } / a"},
		{"array in an object", "{ a: [b, void /}/] }"},
		{"interface", "() => { interface A {} /}/.test(b) }"},
		{"block with a label", "() => { a: {} /}/.test(b) }"},
		{"block of a case", "() => { switch (a) { case b ? c : d: {} /}/.test(e) } }"},
		{"object in a case", "() => { switch (a) { case b ? {} / c : d: e } }"},
		{"condition", "() => { while (a) /}/.test(b) }"},
		{"condition of an async loop", "async () => { for await (const a of b) /}/.test(a) }"},
		{"negation at a line start", "() => { a\n!/}/.test(b) }"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			source := "{" + test.code + "}"
			document := forma.Parse(source, forma.Astro())

			end := document.Roots[0].Bounds().End
			if end != len(source) || len(document.Errors) > 0 {
				t.Errorf("%q ends at %d with the errors %v, want %d with none",
					source, end, document.Errors, len(source))
			}
		})
	}
}
