import { NodeTypes, parse } from "@vue/compiler-dom";

import { markupInputs } from "./inputs.ts";
import { addText, printRow, type Element, type Tree } from "./trees.ts";

const CONTENT_DIRECTIVES = new Set(["html", "text"]);

function vue(source: string): Tree {
  const tree: Tree = { errors: [], elements: [], texts: [] };
  const root = parse(source, {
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
      if (node.props.some((prop: any) => prop.type === NodeTypes.DIRECTIVE && CONTENT_DIRECTIVES.has(prop.name))) continue;
      collect(node.children, element);
    }
  };
  collect(root.children, undefined);
  return tree;
}

for (const input of markupInputs()) {
  const component = `<template>${input}</template>`;
  printRow("vue", component, vue(component));
}
