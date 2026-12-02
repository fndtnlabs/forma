import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { parse as parseAstro } from "@astrojs/compiler-rs";
import { NodeTypes, parse as parseVue } from "@vue/compiler-dom";
import { parse as parseDocument, parseFragment } from "parse5";

const [wpt, tokenizer] = Bun.argv.slice(2);
if (wpt === undefined || tokenizer === undefined) {
  throw new Error("usage: bun reference.ts <wpt html/syntax/parsing/resources> <tokenizer tests>");
}

type Text = { start: number; end: number };
type Element = { name: string; start: number; parent: Element | undefined; texts: Text[] };
type Tree = { errors: [number, number][]; elements: Element[]; texts: Text[] };

const DOCUMENT = /^\s*(?:<!--[\s\S]*?-->\s*)*<(?:!doctype|html|head|body)[\s>]/iv;
const UNREPORTED_ERRORS = new Set([
  "control-character-in-input-stream",
  "missing-doctype",
  "noncharacter-in-input-stream",
  "non-conforming-doctype",
  "surrogate-in-input-stream",
]);
const VUE_CONTENT_DIRECTIVES = new Set(["html", "text"]);
const ASTRO_CODE_ELEMENTS = new Set(["script", "style"]);
const ASTRO_CONTENT_DIRECTIVES = new Set(["x-html", "x-text", "set:html", "set:text"]);

function addText(holder: { texts: Text[] }, start: number, end: number, text: string) {
  if (text.trim() !== "") holder.texts.push({ start, end });
}

function html(source: string): Tree {
  const tree: Tree = { errors: [], elements: [], texts: [] };
  const options = {
    sourceCodeLocationInfo: true,
    onParseError({ code, startOffset, endOffset }: { code: string; startOffset: number; endOffset: number }) {
      if (!UNREPORTED_ERRORS.has(code)) tree.errors.push([startOffset, endOffset]);
    },
  };
  const text = source.replace(/^\ufeff/v, " ");
  const root = DOCUMENT.test(text) ? parseDocument(text, options) : parseFragment(text, options);
  const collect = (nodes: any[], parent: Element | undefined) => {
    for (const node of nodes) {
      const location = node.sourceCodeLocation;
      if (!("tagName" in node)) {
        if (location && node.nodeName === "#text") addText(parent ?? tree, location.startOffset, location.endOffset, node.value);
        continue;
      }
      const children = "content" in node ? node.content.childNodes : node.childNodes;
      if (!location) {
        collect(children, parent);
        continue;
      }
      const element: Element = { name: node.tagName, start: location.startOffset, parent, texts: [] };
      tree.elements.push(element);
      collect(children, element);
    }
  };
  collect(root.childNodes, undefined);
  return tree;
}

function vue(source: string): Tree {
  const tree: Tree = { errors: [], elements: [], texts: [] };
  const root = parseVue(source, {
    parseMode: "sfc",
    onError({ loc }) {
      tree.errors.push([loc?.start.offset ?? 0, loc?.end.offset ?? 0]);
    },
  });
  if (tree.errors.length > 0) return tree;
  const isHtmlTemplate = (node: any) =>
    node.tag === "template" &&
    !node.props.some((prop: any) => prop.type === NodeTypes.ATTRIBUTE && prop.name === "lang" && prop.value?.content !== "html");
  const collect = (nodes: any[], parent: Element | undefined) => {
    for (const node of nodes) {
      const { start, end } = node.loc;
      if (node.type === NodeTypes.TEXT) addText(parent ?? tree, start.offset, end.offset, source.slice(start.offset, end.offset));
      if (node.type !== NodeTypes.ELEMENT) continue;
      const element: Element = { name: node.tag, start: start.offset, parent, texts: [] };
      tree.elements.push(element);
      if (parent === undefined && !isHtmlTemplate(node)) continue;
      if (node.props.some((prop: any) => prop.type === NodeTypes.DIRECTIVE && VUE_CONTENT_DIRECTIVES.has(prop.name))) continue;
      collect(node.children, element);
    }
  };
  collect(root.children, undefined);
  return tree;
}

function astro(source: string): Tree {
  const { ast, diagnostics } = parseAstro(source);
  const failures = diagnostics.filter(({ severity }) => severity === "error");
  if (failures.length > 0) {
    const bytes = new TextEncoder().encode(source);
    const utf16 = (offset: number) => new TextDecoder().decode(bytes.subarray(0, offset)).length;
    const errors = failures.map(({ labels: [label] }): [number, number] => label === undefined ? [0, 0] : [utf16(label.start), utf16(label.end)]);
    return { errors, elements: [], texts: [] };
  }
  const isNode = (value: any) =>
    typeof value === "object" && value !== null && typeof value.type === "string" && typeof value.start === "number" && typeof value.end === "number";
  const nodeAt = (node: any, key: string) => isNode(node?.[key]) ? node[key] : undefined;
  const nodesAt = (node: any, key: string): any[] => Array.isArray(node[key]) ? node[key].filter(isNode) : [];
  const elements = new Map<object, Element>();
  const collectTexts = (holder: { texts: Text[] }, nodes: any[]) => {
    for (const node of nodes) {
      if (node.type === "JSXText") addText(holder, node.start, node.end, source.slice(node.start, node.end));
      if (node.type === "JSXFragment") collectTexts(holder, nodesAt(node, "children"));
    }
  };
  const visit = (value: any, parent: Element | undefined) => {
    if (Array.isArray(value)) {
      for (const item of value) visit(item, parent);
      return;
    }
    if (!isNode(value)) return;
    if (value.type === "JSXElement") {
      collectElement(value, parent);
      return;
    }
    for (const field of Object.values(value)) visit(field, parent);
  };
  const collectElement = (node: any, parent: Element | undefined) => {
    const opening = nodeAt(node, "openingElement");
    const tag = nodeAt(opening, "name");
    if (tag === undefined) return;
    const name = source.slice(tag.start, tag.end);
    const element: Element = { name, start: node.start, parent, texts: [] };
    elements.set(node, element);
    const attributes = nodesAt(opening, "attributes");
    for (const attribute of attributes) {
      const value = nodeAt(attribute, "value");
      const expression = nodeAt(value, "expression");
      if (expression?.type === "JSXElement") collectElement(expression, element);
      else visit(value, element);
    }
    if (ASTRO_CODE_ELEMENTS.has(name)) return;
    const children = nodesAt(node, "children");
    visit(children, element);
    const hasContentDirective = attributes.some((attribute) => {
      const directive = nodeAt(attribute, "name");
      return directive !== undefined && ASTRO_CONTENT_DIRECTIVES.has(source.slice(directive.start, directive.end));
    });
    if (!hasContentDirective) collectTexts(element, children);
  };
  const tree: Tree = { errors: [], elements: [], texts: [] };
  const body = Array.isArray(ast.body) ? ast.body.filter(isNode) : [];
  visit(body, undefined);
  collectTexts(tree, body);
  tree.elements = [...elements.values()];
  return tree;
}

function inputs() {
  const found = new Set<string>();
  for (const file of readdirSync(wpt).filter((name) => name.endsWith(".dat")).sort()) {
    for (const block of readFileSync(join(wpt, file), "utf-8").split(/\n\n(?=#data\n)/)) {
      const match = /^#data\n([\s\S]*?)\n#errors/.exec(block.slice(block.indexOf("#data")));
      if (match !== null && !block.includes("#script-off")) found.add(match[1]!);
    }
  }
  for (const file of readdirSync(tokenizer).filter((name) => name.endsWith(".test")).sort()) {
    const suite = JSON.parse(readFileSync(join(tokenizer, file), "utf-8"));
    for (const test of [...(suite.tests ?? []), ...(suite.xmlViolationTests ?? [])]) {
      if (!test.doubleEscaped && (test.initialStates ?? ["Data state"]).includes("Data state")) found.add(test.input);
    }
  }
  return found;
}

function byteOffsets(text: string) {
  const offsets = new Int32Array(text.length + 1);
  let bytes = 0;
  for (let index = 0; index < text.length; index++) {
    offsets[index] = bytes;
    const code = text.charCodeAt(index);
    if (code < 0x80) bytes += 1;
    else if (code < 0x800) bytes += 2;
    else if (code >= 0xd800 && code < 0xdc00 && index + 1 < text.length) {
      offsets[++index] = bytes;
      bytes += 4;
    } else bytes += 3;
  }
  offsets[text.length] = bytes;
  return offsets;
}

function row(dialect: string, source: string, tree: Tree) {
  const at = byteOffsets(source);
  const parentOf = (element: Element | undefined) => element === undefined ? -1 : at[element.start]!;
  return {
    dialect,
    source,
    errors: tree.errors.map(([start, end]) => [at[start]!, at[end]!]),
    elements: tree.elements.map((element) => ({ name: element.name, start: at[element.start], parent: parentOf(element.parent) })),
    texts: [
      ...tree.texts.map((text) => ({ start: at[text.start], end: at[text.end], parent: -1 })),
      ...tree.elements.flatMap((element) => element.texts.map((text) => ({ start: at[text.start], end: at[text.end], parent: at[element.start] }))),
    ],
  };
}

for (const input of inputs()) {
  console.log(JSON.stringify(row("html", input, html(input))));
  const template = `<template>${input}</template>`;
  console.log(JSON.stringify(row("vue", template, vue(template))));
  console.log(JSON.stringify(row("astro", input, astro(input))));
}
