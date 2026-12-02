# Conformance fixtures

`tokenizer/` holds the html5lib-tests tokenizer suites, copied unchanged from
`html5lib-tests/tokenizer/`. `TestTokenizerConformance` runs them; `divergences.txt` lists each
known difference with its reason.

`<dialect>.jsonl` holds, one JSON string per line, the inputs that the dialect's reference parser
rejects or restructures. `TestReferenceVerdicts` fails when forma reports no error for one of
them. Regenerate them with Bun from the reference parsers' output:

```sh
bun install
bun reference.ts <wpt>/html/syntax/parsing/resources <html5lib-tests>/tokenizer > /tmp/rows.jsonl
bun svelte-reference.ts <folder with svelte installed> <svelte checkout> <sveltekit checkout> <html5lib-tests>/tokenizer >> /tmp/rows.jsonl
bun angular-reference.ts <folder with @angular/compiler installed> <angular>/packages <angular components checkout> <html5lib-tests>/tokenizer >> /tmp/rows.jsonl
go test -run TestReferenceVerdicts -reference /tmp/rows.jsonl ../..
```

`reference.ts` covers HTML (parse5), Vue (`@vue/compiler-dom`) and Astro
(`@astrojs/compiler-rs`) at the versions in `package.json`. The `-reference` run rewrites only
the dialects whose rows the file holds. Read the diff before keeping it, and credit every new
source in `NOTICES.md`.
