// WebKit remembers for as long as the page is open that a file another file imports couldn't be had, and fails whatever
// imports it. src/app/loadAgain.ts gets past that by loading the later file under another address. Here every
// import("./X.js") of the build goes through it. A file that others import too must not run a second time, with a state
// of its own: for that one the other address is a file that only passes on what X.js exports.

import { partFiles } from "./drawing-parts.mjs";

const LATER = /import\(\s*(["'`])\.\/([\w.$-]+\.js)\1\s*\)/g;

/** The name of the file that passes on what name exports. */
const passing = (name) => `again-${name}`;

/** @returns {import("vite").Plugin} */
export function loadAgain() {
  return {
    name: "load-again",
    apply: "build",
    // The bundler names a file before the calls in it change.
    augmentChunkHash: () => LATER.source + loadAgain.toString(),
    generateBundle: {
      order: "post",
      handler(_, bundle) {
        const chunks = Object.values(bundle).filter((f) => f.type === "chunk");
        const shared = new Set(chunks.flatMap((c) => c.imports));
        const passed = new Set();
        /** The files a split file was cut into, for each file that needs it, itself or through another. */
        const partsOf = (file, seen = new Set()) => {
          if (seen.has(file)) return [];
          seen.add(file);
          return [...(partFiles.get(file) ?? []), ...(bundle[file]?.imports ?? []).flatMap((f) => partsOf(f, seen))];
        };
        for (const chunk of chunks) {
          chunk.code = chunk.code.replace(LATER, (call, _quote, name) => {
            const later = bundle[`assets/${name}`];
            if (later?.type !== "chunk") return call;
            const once = shared.has(later.fileName);
            if (once) passed.add(later);
            const parts = partsOf(later.fileName);
            const other = once ? `,"${passing(name)}"` : parts.length ? ",void 0" : "";
            return `cadenzaLoad("${name}",f=>import("./"+f)${other}${parts.length ? "," + JSON.stringify(parts) : ""})`;
          });
        }
        for (const { fileName, exports } of passed) {
          const name = fileName.slice("assets/".length);
          const source = `export*from"./${name}";${exports.includes("default") ? `export{default}from"./${name}";` : ""}`;
          this.emitFile({ type: "asset", fileName: `assets/${passing(name)}`, source });
        }
      },
    },
  };
}
