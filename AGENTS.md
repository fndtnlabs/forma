# forma

A strict Go parser for HTML, Vue, Astro, Svelte and Angular markup. It builds the tree the source spells and reports where a browser or the framework's compiler would restructure or reject it.

## Principles

- **Never laxer than the reference.** Every input the dialect's reference rejects for a syntax reason reports at least one error: parse5 (HTML), `@vue/compiler-dom`, `@astrojs/compiler-rs`, `svelte`, `@angular/compiler`. Stricter is allowed only with the reason written in the golden's first lines or in the `divergences.txt` of a suite. An error on valid input is a bug.
- **Literal tree.** Browser repairs are reported, never applied: no popping, moving or renaming nodes.
- **Parse phase only.** Check what each compiler's parse phase checks; expression code and analysis-phase semantics belong to tools.
- **Linear time.** No token walks the open elements, their children or the rest of the source: what is open answers from `frameStack` and `surroundings`, and a scan that can run twice over the same text keeps its result by position.

## Commands

- Finish only when `task ready` passes.
- Run `GOWORK=off GOTOOLCHAIN=go1.26.0 go test ./...` after using another API of the standard library: `go.mod` targets Go 1.26, and `task ready` runs on the installed Go.
- One golden: `go test -run 'TestGoldens/^<dialect>$/^<name>$' .`, with `-update` to rewrite it.
- `go test -run TestConformanceHTML5Lib -update .` rewrites the suite's `divergences.txt`; a new `unexplained` entry fails until you write its reason.
- Regenerate `testdata/conformance/reference/<dialect>.jsonl` from the reference parser: run `bun install` in that folder, check out the sources at the commits of `NOTICE.md`, write the output of `bun generate-<dialect>.ts` (it prints its usage when run without arguments) to a rows file, then run `go test -run TestConformanceReference -reference <rows> .`. It rewrites only the dialects the rows hold; read the diff before keeping it.
- `task bench`: time and allocations per file.

## Architecture

| What | Where |
| --- | --- |
| What is open, and what stands around it | `frames.go`; the scopes a browser gives it, `scopes.go` |
| Where an expression ends | `expressions.go`, `operands.go`, `interpolation.go` and `typearguments.go`, over the JavaScript tokens of `internal/jsscan` |
| The blocks of Svelte and Angular | `blocks.go` opens, branches and closes them; `svelte_blocks.go` and `angular_blocks.go` read their headers |

- Nested parsing goes through `builder.nested`, which caps the depth and reports `nesting-too-deep`.

## Testing

- A fix starts with a test that fails without it.
- A behaviour change adds a golden under `testdata/<dialect>/`.
- A construct that is read again, looked up among what is open or searched for ahead gets a case in `scale_test.go`.
- `testdata/conformance/reference/*.jsonl` hold inputs that must report an error. Vendor them only from MIT or BSD sources, adding the source and its pin to `NOTICE.md` and its text to the folder's `LICENSE`.
- Never edit `testdata/conformance/html5lib/*.test`; record a difference in its `divergences.txt`.

## References

- `../GO_ARCHITECTURE.md`: the standard of every fndtn Go repository, kept in the folder that holds them. Read it before writing Go here.
