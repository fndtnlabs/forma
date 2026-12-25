<div align="center">
  <h1>forma</h1>
  <p>A strict Go parser for HTML, Vue, Astro, Svelte and Angular markup.</p>
</div>

**forma** parses markup for Go tools that read and rewrite source: linters, formatters and codemods. Every node carries its byte span, and the tree is the one the source spells, not the one a browser builds. `Parse` never fails: it reports every place where a browser or the framework's compiler would restructure or reject the markup, and is **never laxer than the reference parser** of each language. Expressions inside the markup are delimited, not parsed, and the module has no dependencies outside the standard library.

## Getting Started

Requirements: Go 1.26 or later.

> [!WARNING]
> Under active development. Expect breaking changes between versions — pin an exact version with `go get github.com/fndtnlabs/forma@<version>`.

```sh
go get github.com/fndtnlabs/forma@latest
```

## Usage

Parse a document, then read its errors and walk its elements:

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

`forma.Vue()`, `forma.Astro()`, `forma.Svelte()` and `forma.Angular()` read the other languages, and a `forma.Dialect`'s fields describe a language of your own.

## Documentation

The [package documentation](https://pkg.go.dev/github.com/fndtnlabs/forma) covers the tree, the dialects and every error code. [AGENTS.md](AGENTS.md) describes the parser's principles and the rules for changing it. [NOTICE.md](NOTICE.md) lists the vendored test data with its pins and licenses.

## License

[MIT](LICENSE) © Lucas Castro
