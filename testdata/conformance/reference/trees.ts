type Text = { start: number; end: number };

export type Element = { name: string; start: number; parent: Element | undefined; texts: Text[] };
export type Tree = { errors: [number, number][]; elements: Element[]; texts: Text[] };

export function addText(holder: { texts: Text[] }, start: number, end: number, text: string) {
  if (text.trim() !== "") holder.texts.push({ start, end });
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

export function printRow(dialect: string, source: string, tree: Tree) {
  const at = byteOffsets(source);
  const parentOf = (element: Element | undefined) => element === undefined ? -1 : at[element.start]!;
  console.log(JSON.stringify({
    dialect,
    source,
    errors: tree.errors.map(([start, end]) => [at[start]!, at[end]!]),
    elements: tree.elements.map((element) => ({ name: element.name, start: at[element.start], parent: parentOf(element.parent) })),
    texts: [
      ...tree.texts.map((text) => ({ start: at[text.start], end: at[text.end], parent: -1 })),
      ...tree.elements.flatMap((element) => element.texts.map((text) => ({ start: at[text.start], end: at[text.end], parent: at[element.start] }))),
    ],
  }));
}
