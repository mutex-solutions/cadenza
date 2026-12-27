// Excalidraw ships prebundled: even a single module is too large for a later chunk.
// Cut the final editor at declaration boundaries. A shared module links the parts
// in source order so a later function is hoisted but initializers still run in order.
import { analyze } from "eslint-scope";
import { parseSync } from "vite";

// A module can read but not assign an imported binding. Keep every assignment
// together with its declaration, including assignments inside callbacks.
function groups(body, code, variables) {
  const spans = [];
  for (const v of variables) {
    const positions = v.identifiers.map((id) => id.start);
    for (const ref of v.references) if (ref.isWrite()) positions.push(ref.identifier.start);
    if (positions.length > 1) spans.push([Math.min(...positions), Math.max(...positions)]);
  }
  const blocks = [];
  function add(start, text) {
    if (!blocks.length || !spans.some(([left, right]) => left < start && start <= right)) blocks.push({ start, text: "" });
    blocks.at(-1).text += text + ";\n";
  }
  for (const node of body) {
    if (node.type === "VariableDeclaration") {
      for (const d of node.declarations) add(d.start, `${node.kind} ${code.slice(d.start, d.end)}`);
    } else add(node.start, code.slice(node.start, node.end));
  }
  return blocks;
}

function splitDrawing(code, name) {
  const { program, errors } = parseSync(name, code, { range: true, sourceType: "module" });
  if (errors.length) throw new Error(errors[0].message);
  const { variables } = analyze(program, { sourceType: "module", ecmaVersion: 2024 }).scopes.find((s) => s.type === "module");
  const body = [...program.body];
  const entry = body.pop();
  if (entry.type !== "ExportNamedDeclaration" || entry.source || entry.declaration) throw new Error("Expected named drawing exports");
  const parts = [];
  // Aim below 50 KB after Brotli. The regular bundle check measures every part.
  for (const { start, text } of groups(body, code, variables)) {
    if (!parts.length || parts.at(-1).text.length + text.length > 135000) {
      parts.push({ start, text: "", imports: new Set(), exports: new Set() });
    }
    parts.at(-1).text += text;
  }
  const owner = (node) => parts.findLast((p) => p.start <= node.start);
  for (const v of variables) {
    const source = owner(v.identifiers[0]);
    for (const ref of v.references) {
      if (ref.identifier.start >= entry.start) source.exports.add(v.name);
      else {
        const target = owner(ref.identifier);
        if (source === target) continue;
        source.exports.add(v.name);
        target.imports.add(v.name);
      }
    }
  }
  const files = new Map();
  const links = name.replace("drawing-", "drawingLinks-");
  let index = "";
  parts.forEach((part, i) => {
    const file = name.replace("drawing-", `drawing${i}-`);
    index += `export {${[...part.exports]}} from './${file}';\n`;
    files.set(file, `import {${[...part.imports]}} from './${links}';\n${part.text}export {${[...part.exports]}};`);
  });
  files.set(links, index);
  const names = entry.specifiers.map((s) => code.slice(s.start, s.end));
  return { files, entry: `export {${names}} from './${links}';` };
}

/** @returns {import("vite").Plugin} */
export function drawingParts() {
  return {
    name: "drawing-parts",
    apply: "build",
    augmentChunkHash(chunk) {
      if (chunk.name === "drawing") return groups.toString() + splitDrawing.toString();
    },
    generateBundle: {
      order: "post",
      handler(_, bundle) {
        for (const chunk of Object.values(bundle)) {
          if (chunk.type !== "chunk" || chunk.name !== "drawing") continue;
          const { entry, files } = splitDrawing(chunk.code, chunk.fileName.slice("assets/".length));
          for (const [name, source] of files) this.emitFile({ type: "asset", fileName: `assets/${name}`, source });
          chunk.code = entry;
        }
      },
    },
  };
}
