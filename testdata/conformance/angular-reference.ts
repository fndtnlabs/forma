import { readdirSync, readFileSync } from "node:fs";
import { join, relative, resolve } from "node:path";

const [installed, ...roots] = Bun.argv.slice(2);
if (installed === undefined || roots.length === 0) {
  throw new Error("usage: bun angular-reference.ts <folder with @angular/compiler installed> <angular packages folder | components checkout | tokenizer tests | folder of .html>...");
}

const compiler = await import(resolve(installed, "node_modules/@angular/compiler/fesm2022/compiler.mjs"));
const { HtmlParser, parseTemplate, VERSION } = compiler;

function walk(root: string, visit: (path: string) => void) {
  for (const entry of readdirSync(root, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name.startsWith(".")) continue;
    const path = join(root, entry.name);
    if (entry.isDirectory()) walk(path, visit);
    else if (entry.isFile()) visit(path);
  }
}

function tokenizerInputs(root: string, found: Map<string, string>) {
  for (const file of readdirSync(root).filter((name) => name.endsWith(".test")).sort()) {
    const suite = JSON.parse(readFileSync(join(root, file), "utf-8"));
    for (const test of [...(suite.tests ?? []), ...(suite.xmlViolationTests ?? [])]) {
      if (!test.doubleEscaped && (test.initialStates ?? ["Data state"]).includes("Data state")) {
        found.set(test.input, join(root, file));
      }
    }
  }
}

const specFolders = ["packages/compiler/test/ml_parser", "packages/compiler/test/render3"];

function literals(code: string) {
  const found: string[] = [];
  for (let index = 0; index < code.length; index++) {
    const character = code[index];
    if (character === "/" && code[index + 1] === "/") {
      index = code.indexOf("\n", index);
      if (index < 0) break;
    } else if (character === "/" && code[index + 1] === "*") {
      index = code.indexOf("*/", index + 2) + 1;
      if (index <= 0) break;
    } else if (character === "'" || character === '"' || character === "`") {
      let text = "";
      let end = index + 1;
      let plain = true;
      for (; end < code.length && code[end] !== character; end++) {
        if (code[end] === "\n" && character !== "`") { plain = false; break; }
        if (character === "`" && code[end] === "$" && code[end + 1] === "{") plain = false;
        if (code[end] !== "\\") { text += code[end]; continue; }
        end++;
        const escaped = code[end];
        const simple: Record<string, string> = { n: "\n", t: "\t", r: "\r", b: "\b", f: "\f", v: "\v", "0": "\0" };
        if (escaped in simple) text += simple[escaped];
        else if (escaped === "u" && code[end + 1] === "{") {
          const close = code.indexOf("}", end);
          text += String.fromCodePoint(parseInt(code.slice(end + 2, close), 16));
          end = close;
        } else if (escaped === "u") { text += String.fromCharCode(parseInt(code.slice(end + 1, end + 5), 16)); end += 4; }
        else if (escaped === "x") { text += String.fromCharCode(parseInt(code.slice(end + 1, end + 3), 16)); end += 2; }
        else if (escaped === "\n") {}
        else text += escaped;
      }
      if (plain && /[<@{}&]/.test(text)) found.push(text);
      index = end;
    }
  }
  return found;
}

function inputs() {
  const found = new Map<string, string>();
  for (const root of roots) {
    if (readdirSync(root).some((name) => name.endsWith(".test"))) {
      tokenizerInputs(root, found);
      continue;
    }
    walk(root, (path) => {
      if (path.endsWith(".html")) found.set(readFileSync(path, "utf-8"), path);
      else if (path.endsWith("_spec.ts") && specFolders.some((folder) => path.includes(folder))) {
        for (const literal of literals(readFileSync(path, "utf-8"))) found.set(literal, path);
      }
    });
  }
  return found;
}

function byteOffset(text: string, index: number) {
  return Buffer.byteLength(text.slice(0, index), "utf-8");
}

const semantic = [
  /^Parser Error: /, /^Lexer Error: /, /^Empty expressions are not allowed/, /^Cannot use pipes in track expressions/,
  /^Animation trigger is missing/, /^Property name is missing in binding/, /^Event name is missing in binding/,
  /^Animation event name is missing in binding/, /^The animation trigger output event/,
  /^The provided animation output phase value/, /^Reference does not have a name/, /^Reference ".*" is defined more than once/,
  /^"-" is not allowed in (reference|variable) names/, /^Variable does not have a name/,
  /^"let-" is only supported on ng-template elements/, /^Unsupported expression in a two-way binding/,
  /^Binding to event (attribute|property)/, /^Attribute bindings are not supported on ng-container/,
  /^Can't have multiple template bindings/, /^Translating attribute/, /^Cannot mark an element as translatable/,
  /option of the "viewport" trigger/, /^Options of the "viewport" trigger/, /^Options parameter of the "viewport" trigger/,
  /^The "root" option is not supported/, /^Spread operator are not allowed/, /^Assigning animation triggers/,
];

const blockParameters = [
  /^@for loop must have a "track" expression/, /^@for loop does not have an expression/,
  /^Cannot parse expression\. @for loop expression must match/, /^@for loop item name cannot be one of/,
  /^Unknown "let" parameter variable/, /^Invalid .* "let" parameter/, /^"let" parameter must be/, /^Duplicate ".*" parameter variable/,
  /^@for loop can only have one "track" expression/, /^Unrecognized @for loop parameter/,
  /^@(empty|else|default|error|boundary) block cannot have parameters/, /^@(switch|case) block must have exactly one parameter/,
  /^Conditional block does not have an expression/, /^Unrecognized conditional parameter/, /^"as" expression /,
  /^Conditional can only have one "as" expression/, /^Unclosed parentheses in expression/,
  /^@(placeholder|loading) block can only have one ".*" parameter/, /^Could not parse time value of (parameter|trigger)/,
  /^Unrecognized parameter in @(placeholder|loading) block/, /^Cannot specify multiple name parameters/,
  /^Block names cannot be quoted in @defer blocks/, /^Invalid block name/, /^Unrecognized trigger/,
  /^Cannot specify additional `hydrate` triggers/, /^Could not find ".*" keyword in expression/,
  /^Duplicate ".*" trigger is not allowed/, /trigger can only have zero or one parameters/,
  /trigger must have exactly one parameter/, /trigger cannot have parameters/, /hydration trigger cannot have a/,
  /^Hydration trigger ".*" cannot have/, /^Unexpected token "/, /^Unexpected end of expression/,
  /^Unknown context variable/, /^@error block can only have one "when" expression/, /^Unrecognized @error block parameter/,
  /^@boundary block can only have one unconditional @error block/, /^Unconditional @error block must be the last/,
  /^@content block must have one or two parameters/, /^@content block must have exactly one name parameter/,
  /^@content name must be a valid JavaScript identifier/, /^@content block variables /,
  /^Invalid variable name in @content block/, /^Variable name ".*" must be a valid JavaScript identifier/,
  /^Duplicate variable name ".*" in @content block/, /^@let declaration value cannot be empty/,
];

function counts(failure: { phase: string; message: string }) {
  if (failure.phase === "crash" || semantic.some((pattern) => pattern.test(failure.message))) return false;
  return failure.phase !== "template" || !blockParameters.some((pattern) => pattern.test(failure.message));
}

const url = "template.html";
const leadingTriviaChars = [" ", "\n", "\r", "\t"];

function report(source: string, error: any, phase: string) {
  const span = error.span;
  const start = span ? byteOffset(source, span.start.offset) : 0;
  const end = span ? byteOffset(source, Math.max(span.start.offset, span.end.offset)) : 0;
  return { phase, message: String(error.msg ?? error.message).split("\n")[0], start, end };
}

process.stderr.write(`@angular/compiler ${VERSION.full}\n`);

for (const [source, path] of inputs()) {
  let failures: ReturnType<typeof report>[] = [];
  try {
    const html = new HtmlParser().parse(source, url, {
      tokenizeExpansionForms: true, tokenizeBlocks: true, tokenizeLet: true, leadingTriviaChars,
    });
    failures = html.errors.map((error: any) => report(source, error, "html"));
    if (failures.length === 0) {
      const parsed = parseTemplate(source, url, { preserveWhitespaces: true });
      failures = (parsed.errors ?? []).map((error: any) => report(source, error, "template"));
    }
  } catch (error: any) {
    failures = [{ phase: "crash", message: String(error?.message).split("\n")[0], start: 0, end: 0 }];
  }
  const origin = roots.reduce((best, root) => {
    const candidate = relative(join(root, ".."), path);
    return candidate.length < best.length ? candidate : best;
  }, path);
  const errors = failures.filter(counts).map((failure) => [failure.start, failure.end]);
  console.log(JSON.stringify({ dialect: "angular", source, errors, origin, failures }));
}
