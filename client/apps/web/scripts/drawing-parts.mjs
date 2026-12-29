// Excalidraw ships prebundled: even a single module is too large for a later chunk.
// Cut the final editor at declaration boundaries. A shared module links the parts
// and runs them in source order. A part alone only declares: its variables and functions are there, and what gives them
// their values waits in run(). So whichever file of them a browser asks for first, as after an outage, nothing runs early.
import { analyze } from "eslint-scope";
import { parseSync } from "vite";

const RUN = "runDrawingPart";

/** The names a declaration gives, also in a pattern. */
function names(pattern) {
  if (!pattern) return [];
  if (pattern.type === "Identifier") return [pattern.name];
  if (pattern.type === "ObjectPattern") return pattern.properties.flatMap((p) => names(p.value ?? p.argument));
  if (pattern.type === "ArrayPattern") return pattern.elements.flatMap(names);
  return names(pattern.left ?? pattern.argument);
}

/** A statement as what stands in the file (top), the variables it needs there, and what run() does (run). */
function pieces(node, code) {
  const text = (n) => code.slice(n.start, n.end);
  if (node.type === "ImportDeclaration" || node.type === "FunctionDeclaration")
    return [{ start: node.start, top: text(node) + ";\n", run: "", vars: [] }];
  if (node.type === "ClassDeclaration")
    return [{ start: node.start, top: "", run: `${node.id.name}=${text(node)};\n`, vars: [node.id.name] }];
  if (node.type !== "VariableDeclaration") return [{ start: node.start, top: "", run: text(node) + ";\n", vars: [] }];
  return node.declarations.map((d) => {
    const run = !d.init ? "" : d.id.type === "Identifier" ? `${text(d)};\n` : `(${text(d)});\n`;
    return { start: d.start, top: "", run, vars: names(d.id) };
  });
}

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
  for (const { start, top, run, vars } of body.flatMap((node) => pieces(node, code))) {
    if (!blocks.length || !spans.some(([left, right]) => left < start && start <= right))
      blocks.push({ start, top: "", run: "", vars: [] });
    const block = blocks.at(-1);
    block.top += top;
    block.run += run;
    block.vars.push(...vars);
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
  if (code.includes(RUN)) throw new Error(`The drawing editor has a name of its own like ${RUN}`);
  const parts = [];
  // Aim below 50 KB after Brotli. The regular bundle check measures every part.
  for (const { start, top, run, vars } of groups(body, code, variables)) {
    const last = parts.at(-1);
    if (!last || last.top.length + last.run.length + top.length + run.length > 135000)
      parts.push({ start, top: "", run: "", vars: new Set(), imports: new Set(), exports: new Set() });
    const part = parts.at(-1);
    part.top += top;
    part.run += run;
    for (const name of vars) part.vars.add(name);
  }
  const owner = (node) => parts.findLast((p) => p.start <= node.start);
  for (const v of variables) {
    const source = owner(v.identifiers[0]);
    if (!source.vars.has(v.name) && !["FunctionName", "ImportBinding"].includes(v.defs[0].type)) {
      // Such as a var in a loop. run() has it for itself, so nothing else may use it.
      const { start, end } = body.findLast((n) => n.start <= v.identifiers[0].start);
      if (v.references.every((r) => start <= r.identifier.start && r.identifier.end <= end)) continue;
      throw new Error(`${v.name} is declared inside a statement and used outside it`);
    }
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
  let runs = "";
  parts.forEach((part, i) => {
    const file = name.replace("drawing-", `drawing${i}-`);
    index += `import {${RUN} as run${i}} from './${file}';export {${[...part.exports]}} from './${file}';\n`;
    runs += `run${i}();`;
    const declared = part.vars.size ? `var ${[...part.vars]};\n` : "";
    // The link file comes after the part's own imports: it runs the parts, and those files must have run before.
    const linked = `import {${[...part.imports]}} from './${links}';\n`;
    const source = `${declared}${part.top}${linked}function ${RUN}(){\n${part.run}}\n`;
    files.set(file, `${source}export {${[RUN, ...part.exports]}};`);
  });
  files.set(links, index + runs);
  const shown = entry.specifiers.map((s) => code.slice(s.start, s.end));
  return { files, entry: `export {${shown}} from './${links}';` };
}

/** The files each split file was cut into. The bundler doesn't know them, so nothing else names them (load-again.mjs). */
export const partFiles = new Map();

/** @returns {import("vite").Plugin} */
export function drawingParts() {
  return {
    name: "drawing-parts",
    apply: "build",
    augmentChunkHash(chunk) {
      if (chunk.name === "drawing") return [RUN, names, pieces, groups, splitDrawing].join();
    },
    generateBundle: {
      order: "post",
      handler(_, bundle) {
        for (const chunk of Object.values(bundle)) {
          if (chunk.type !== "chunk" || chunk.name !== "drawing") continue;
          const { entry, files } = splitDrawing(chunk.code, chunk.fileName.slice("assets/".length));
          for (const [name, source] of files) this.emitFile({ type: "asset", fileName: `assets/${name}`, source });
          partFiles.set(chunk.fileName, [...files.keys()]);
          chunk.code = entry;
        }
      },
    },
  };
}
