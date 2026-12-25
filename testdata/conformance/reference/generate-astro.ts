import { parse } from "@astrojs/compiler-rs";

import { markupInputs } from "./inputs.ts";
import { addText, printRow, type Element, type Tree } from "./trees.ts";

const CODE_ELEMENTS = new Set(["script", "style"]);
const CONTENT_DIRECTIVES = new Set(["x-html", "x-text", "set:html", "set:text"]);

function astro(source: string): Tree {
  const { ast, diagnostics } = parse(source);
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
    if (CODE_ELEMENTS.has(name)) return;
    const children = nodesAt(node, "children");
    visit(children, element);
    const hasContentDirective = attributes.some((attribute) => {
      const directive = nodeAt(attribute, "name");
      return directive !== undefined && CONTENT_DIRECTIVES.has(source.slice(directive.start, directive.end));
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

for (const input of markupInputs()) printRow("astro", input, astro(input));
