import { parse as parseDocument, parseFragment } from "parse5";

import { markupInputs } from "./inputs.ts";
import { addText, printRow, type Element, type Tree } from "./trees.ts";

const DOCUMENT = /^\s*(?:<!--[\s\S]*?-->\s*)*<(?:!doctype|html|head|body)[\s>]/iv;
const UNREPORTED_ERRORS = new Set([
  "control-character-in-input-stream",
  "missing-doctype",
  "noncharacter-in-input-stream",
  "non-conforming-doctype",
  "surrogate-in-input-stream",
]);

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

for (const input of markupInputs()) printRow("html", input, html(input));
