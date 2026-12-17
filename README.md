# forma

A strict Go parser for HTML, Vue, Astro, Svelte and Angular markup, for tools that read and
rewrite source: linters, formatters and codemods.

[![Go Reference](https://pkg.go.dev/badge/github.com/fndtnlabs/forma.svg)](https://pkg.go.dev/github.com/fndtnlabs/forma)
[![CI](https://github.com/fndtnlabs/forma/actions/workflows/ci.yml/badge.svg)](https://github.com/fndtnlabs/forma/actions/workflows/ci.yml)

Every node carries its byte span, and the tree is the one the source spells, not the one a
browser builds. `Parse` never fails: it reports every place where a browser or the framework's
compiler would restructure or reject the markup, and is never laxer than the reference parser of
each language. Expressions inside the markup are delimited, not parsed. No dependencies outside
the standard library.

## Install

```sh
go get github.com/fndtnlabs/forma@latest
```

forma supports the two latest Go releases, Go 1.26 and 1.27.

## Usage

```go
source := "<ul>\n  <li>One\n  <li>Two</li>\n</ul>"
document := forma.Parse(source, forma.HTML())

for _, found := range document.Errors {
	fmt.Println(found.Code, source[found.Start:found.End])
}

for element := range document.Elements() {
	fmt.Println(element.Name, element.Span)
}
```

```text
implied-end <li>
ul {0 35}
li {7 30}
li {17 29}
```

`forma.Vue()`, `forma.Astro()`, `forma.Svelte()` and `forma.Angular()` read the other
languages, and a `forma.Dialect`'s fields describe a language of your own. See the
[package documentation](https://pkg.go.dev/github.com/fndtnlabs/forma) for the tree, the dialects
and every error code.

## License

MIT, see [LICENSE](LICENSE). Test data credits and their licenses are in [NOTICES.md](NOTICES.md).
