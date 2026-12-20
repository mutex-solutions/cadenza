import { visualizer } from "rollup-plugin-visualizer";
import { defineConfig } from "vite";

// BUNDLE_MAP=1 also writes bundle-map.html (outside dist/, so it is never
// served): what each chunk is made of. CI keeps it as an artifact.
const bundleMap = process.env.BUNDLE_MAP === "1";

// `pnpm dev` sends API calls to a local server; CADENZA_API picks another one.
const api = process.env.CADENZA_API ?? "http://localhost:8080";

// The Go server embeds dist/ and serves it at "/", with unknown paths
// falling back to index.html (thread URLs are /t/<id>). Build settings follow
// CONTRIBUTING.md "Bundle size": modern browsers only (no legacy build or
// polyfills), hashed file names under assets/, and the build script writes
// Brotli and gzip copies the server sends as they are.
export default defineConfig({
  plugins: bundleMap ? [visualizer({ filename: "bundle-map.html", gzipSize: true })] : [],
  server: {
    proxy: {
      "/api/v1": { target: api, ws: false },
      "/blob": { target: api },
    },
  },
  build: {
    outDir: "dist",
    target: "es2022",
    sourcemap: false,
    modulePreload: { polyfill: false },
    // The bundle budgets (client/size-budgets.json) are checked by
    // tools/bundle-size, against main, on every pull request.
    chunkSizeWarningLimit: 4000,
    // Rolldown 1.3 (Vite 8.4) merges shared chunks into the lazy diagram
    // chunks, making two of them over 100 KB; keep shared code in its own
    // chunks so each later chunk stays within its budget.
    rolldownOptions: { experimental: { chunkOptimization: { avoidRedundantChunkLoads: false } } },
  },
  test: {
    environment: "happy-dom",
    setupFiles: ["./src/app/test/setup.ts"],
    // Let styles.test.ts read the real stylesheet (other CSS stays stubbed).
    css: { include: [/styles\.css/] },
  },
});
