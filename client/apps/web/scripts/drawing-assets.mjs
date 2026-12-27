// Excalidraw tries a CDN even when a local font exists. Keep both paths on this origin.
import { cpSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
const fonts = fileURLToPath(new URL("../node_modules/@excalidraw/excalidraw/dist/prod/fonts", import.meta.url));
/** @returns {import("vite").Plugin} */
export function drawingAssets() {
  return {
    name: "drawing-assets",
    // The app policy does not allow the WebAssembly font subsetter. Embed the original WOFF2 instead.
    load(id) {
      if (!id.includes("@excalidraw/excalidraw")) return;
      if (id.endsWith("/subset-worker.chunk.js")) return "export const WorkerUrl = null";
      if (id.endsWith("/subset-shared.chunk.js"))
        return `export const Commands={};export function toBase64(buffer){let binary="";for(const byte of new Uint8Array(buffer))binary+=String.fromCharCode(byte);return "data:font/woff2;base64,"+btoa(binary)}export {toBase64 as subsetToBase64}`;
    },
    transform(code, id) {
      if (!id.includes("@excalidraw/excalidraw")) return;
      // Canvas uses the English default and has no language picker. Remove the other
      // entries from the editor's import map before Vite builds their lazy chunks.
      if (code.includes("./locales/en.json")) {
        code = code.replace(/"\.\/locales\/(?!en\.json)[\w-]+\.json":\(\)=>import\("\.\/locales\/[\w-]+\.js"\),?/g, "");
      }
      if (code.includes("https://esm.sh/"))
        return code
          .replace(/typeof Worker<"u"/g, "false")
          .replace(/`https:\/\/esm\.sh\/[^;]+?\/dist\/prod\/`/g, 'new URL("/drawing-fonts/",location.origin).href');
      return code;
    },
    generateBundle(_, bundle) {
      for (const file of Object.values(bundle)) {
        if (file.type === "chunk" && file.code.includes("https://esm.sh/"))
          this.error("The drawing editor contains an external font fallback.");
      }
    },
    configureServer(server) {
      server.middlewares.use("/drawing-fonts/fonts/", (req, res, next) => {
        if (!/^\/[a-zA-Z0-9_-]+\/[a-zA-Z0-9_-]+\.woff2$/.test(req.url ?? "")) return next();
        try {
          res.setHeader("Content-Type", "font/woff2");
          res.end(readFileSync(fonts + req.url));
        } catch {
          next();
        }
      });
    },
    writeBundle({ dir }) {
      cpSync(fonts, `${dir}/drawing-fonts/fonts`, { recursive: true, filter: (path) => !/(Xiaolai|Liberation)/.test(path) });
    },
  };
}
