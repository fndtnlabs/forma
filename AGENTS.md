# forma

A strict Go parser for HTML, Vue, Astro, Svelte and Angular markup. It builds the tree the source spells and reports where a browser or the framework's compiler would restructure or reject it.

## Principles

- **Never laxer than the reference.** Every input the dialect's reference rejects for a syntax reason reports at least one error: parse5 (HTML), `@vue/compiler-dom`, `@astrojs/compiler-rs`, `svelte`, `@angular/compiler`. Stricter is allowed only with the reason written in the golden header or `testdata/conformance/divergences.txt`. An error on valid input is a bug.
- **Literal tree.** Browser repairs are reported, never applied: no popping, moving or renaming nodes.
- **Parse phase only.** Check what each compiler's parse phase checks; expression code and analysis-phase semantics belong to tools.
- **Lossless spans.** Every `Span` slices exactly its source.
- **Generic core.** Core files never test which dialect is active; language behaviour enters through `Dialect` fields, expression syntaxes and a preset's `presetRules`. `TestCoreNamesNoPreset` fails when a core file names an identifier declared in a preset file.

## Commands

- Finish only when `task ready` and `GOTOOLCHAIN=go1.26.0 go test ./...` pass; `go.mod` targets Go 1.26, so use no newer API.
- The shared tasks (`lint-config`, `fmt`, `lint`, `test`, `ready`) come from the `fndtnlabs/ci` release that `Taskfile.yml` includes, pinned by its checksum; the Taskfile adds `build`, `fuzz` and `bench`.
- `.golangci.yml` is generated: `task lint-config` merges that release's `base.yml` with `.golangci.local.yml`, and `lint` and `fmt` run it first. Change the local file, never the generated one, and commit both.
- One golden: `go test -run 'TestGoldens/^<dialect>$/^<name>$' .`. Add `-update` to rewrite it from the code's output, then read the `testdata/` diff before keeping it.
- `go test -run TestTokenizerConformance -update .` rewrites `testdata/conformance/divergences.txt`; a new `unexplained` entry fails until you write its reason.
- `task bench`: allocations per file must not rise.

## Architecture

| What | Where |
| --- | --- |
| Behaviour of one language | its preset files: `html.go`, `vue.go`, `astro.go`, `svelte.go`, `svelte_blocks.go`, `angular.go`, `angular_blocks.go` |
| Behaviour two dialects share or a `Dialect` field describes | the core files, reached from presets through `presetRules` hooks |
| A new error code | `errors.go`, its doc comment and `ErrorCodes()`, under its WHATWG name when one exists |
| Code that needs no type of the package | `internal/` |

- Nested parsing goes through `builder.nested`, which caps depth and reports `nesting-too-deep`.

## Conventions

- Write doc comments only on exported identifiers and the package clause; write no other comments.

## Testing

- A behaviour change adds a golden under `testdata/<dialect>/` that fails without it, whose first lines say why the output is right.
- `testdata/conformance/*.jsonl` hold must-report inputs; vendor them only from MIT or BSD sources, adding the source and its license text to `NOTICES.md`.

## References

- `testdata/conformance/README.md`: before regenerating conformance fixtures.
