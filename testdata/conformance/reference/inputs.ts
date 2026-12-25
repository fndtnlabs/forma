import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";

const TOKENIZER_TESTS = join(import.meta.dir, "../html5lib");
const TREE_CONSTRUCTION_TESTS = "html/syntax/parsing/resources";

export function checkouts<Names extends readonly string[]>(...names: Names) {
  const paths = Bun.argv.slice(2);
  if (paths.length !== names.length) {
    throw new Error(`usage: bun ${relative(process.cwd(), Bun.main)} ${names.map((name) => `<${name} checkout>`).join(" ")}`);
  }
  return paths as { [Index in keyof Names]: string };
}

export function filesIn(root: string): string[] {
  return readdirSync(root, { withFileTypes: true }).flatMap((entry) => {
    if (entry.name === "node_modules" || entry.name.startsWith(".")) return [];
    const path = join(root, entry.name);
    if (entry.isDirectory()) return filesIn(path);
    return entry.isFile() ? [path] : [];
  });
}

function namesIn(folder: string, extension: string) {
  return readdirSync(folder).filter((name) => name.endsWith(extension)).sort();
}

export function tokenizerInputs() {
  const found = new Map<string, string>();
  for (const name of namesIn(TOKENIZER_TESTS, ".test")) {
    const path = join(TOKENIZER_TESTS, name);
    const suite = JSON.parse(readFileSync(path, "utf-8"));
    for (const test of [...(suite.tests ?? []), ...(suite.xmlViolationTests ?? [])]) {
      if (!test.doubleEscaped && (test.initialStates ?? ["Data state"]).includes("Data state")) found.set(test.input, path);
    }
  }
  return found;
}

export function markupInputs() {
  const [wpt] = checkouts("web-platform-tests");
  const folder = join(wpt, TREE_CONSTRUCTION_TESTS);
  const found = new Set<string>();
  for (const name of namesIn(folder, ".dat")) {
    for (const block of readFileSync(join(folder, name), "utf-8").split(/\n\n(?=#data\n)/)) {
      const match = /^#data\n([\s\S]*?)\n#errors/.exec(block.slice(block.indexOf("#data")));
      if (match !== null && !block.includes("#script-off")) found.add(match[1]!);
    }
  }
  return found.union(new Set(tokenizerInputs().keys()));
}

export function byteOffset(text: string, index: number) {
  return Buffer.byteLength(text.slice(0, index), "utf-8");
}
