import { defineConfig } from "vite";
import { editorChunkGroups } from "./src/chunks.ts";

// Builds the test page the way the web app is built, so the sizes of its files say what the web app will ship.
export default defineConfig({
  base: "./",
  build: {
    outDir: "dist/web",
    target: "es2022",
    sourcemap: false,
    modulePreload: { polyfill: false },
    rolldownOptions: {
      input: ["harness.html"],
      experimental: { chunkOptimization: { avoidRedundantChunkLoads: false } },
      output: { codeSplitting: { includeDependenciesRecursively: false, groups: editorChunkGroups() } },
    },
  },
});
