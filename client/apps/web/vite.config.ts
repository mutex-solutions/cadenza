import { drawingParts } from "./scripts/drawing-parts.mjs";
import { keysPage } from "./scripts/keys-page.mjs";
import { loadAgain } from "./scripts/load-again.mjs";
import { drawingAssets } from "./scripts/drawing-assets.mjs";
import { joinedGroups } from "./scripts/joined-files.mjs";
import { visualizer } from "rollup-plugin-visualizer";
import { editorChunkGroups } from "@cadenza/note-editor/chunks";
import { defineConfig } from "vite";
import { preloadFont } from "./scripts/preload-font.mjs";
import { smallStart } from "./scripts/small-start.mjs";
import { woff2Only } from "./scripts/woff2-only.mjs";

// BUNDLE_MAP=1 also writes bundle-map.html (outside dist/, so it is never
// served): what each chunk is made of. CI keeps it as an artifact.
const bundleMap = process.env.BUNDLE_MAP === "1";

// `pnpm dev` sends API calls to a local server; CADENZA_API picks another one.
const api = process.env.CADENZA_API ?? "http://localhost:8080";

const AFTER_START = new RegExp(
  "/client/(?:" +
    [
      "apps/web/src/(?:app/(?:actions|clipboard|land|laterCalls|useLatest)|features/(?:artifact/(?:paths|note/(?:fetchEditor|loadEditor|pasted(?:Html|Text)|typedAhead))|library/(?:copyRowLink|starRow)|sources/wording))",
      "packages/app-transport/src/(?:api\\.later\\.gen|exactNumbers|fileNames|sayWhy|titleWords|download|storedFiles|sync/(?:deviceChange|emptyState))",
      "packages/app-state/src/(?:exactFormat|fileSize|whenServerSays|retry|accounts/accounts|artifact/(?:access|offlineHint|tooLong)|library/(?:filterOptions|news|searchWords|starTaps)|links/webAddress|recent/opened|signin/appSignIn|sharing/(?:questions|theirLine)|sources/(?:hosts|linkPlaces))",
      "packages/strings/src/(?:untitledCanvas|screens/(?:keys|leaving|libraryLater|menu|noteEditor|toast))",
      "packages/ui-web/src/(?:Icon|Segmented|focus|useOpeningClick)",
    ].join("|") +
    ")\\.tsx?$",
);

// The Go server embeds dist/ and serves it at "/", falling back to index.html
// for unknown paths. Modern browsers only (no legacy build or polyfills), as
// CONTRIBUTING.md "Bundle size" asks.
export default defineConfig({
  resolve: { dedupe: ["react", "react-dom", "@excalidraw/mermaid-to-excalidraw"] },
  optimizeDeps: { exclude: ["@excalidraw/excalidraw"] },
  plugins: [
    drawingAssets(),
    drawingParts(),
    loadAgain(),
    preloadFont(),
    smallStart(),
    keysPage(),
    ...(bundleMap ? [visualizer({ filename: "bundle-map.html", gzipSize: true })] : []),
  ],
  css: { postcss: { plugins: [woff2Only()] } },
  server: {
    // client/, the one file beside it that the licences page shows, and in tests the words the server records
    // (trace.test.tsx reads them from its Go file).
    fs: {
      allow: [
        "../..",
        // Vite checks both the file path and the full import id.
        "../../../THIRD_PARTY_LICENSES",
        "../../../THIRD_PARTY_LICENSES?raw",
        ...(process.env.VITEST ? ["../../../internal/domain/librarydomain"] : []),
      ],
    },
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
    rolldownOptions: {
      optimization: { inlineConst: true },
      experimental: { chunkOptimization: { avoidRedundantChunkLoads: false } },
      // All startup code in one file: it is always loaded together, and one file compresses better than twenty. The
      // note editor's packages are each cut small enough for a later chunk: a group takes its own packages only.
      output: {
        codeSplitting: {
          includeDependenciesRecursively: false,
          groups: [
            { name: "app", tags: ["$initial"] },
            ...editorChunkGroups(),
            { name: "editorWords", test: /screens\/drawing\.ts$/ },
            { name: "drawing", test: /drawing\/engine\.tsx$/, includeDependenciesRecursively: true },
            // What only later screens need of modules the first load has too, beside the calls they make: many of them take
            // it, so it is one file. It takes nothing but what the startup file has.
            { name: "afterStart", test: AFTER_START },
            // The small files that many later screens share.
            ...joinedGroups(),
          ],
        },
      },
    },
  },
  test: {
    environment: "happy-dom",
    setupFiles: ["./src/app/test/setup.ts"],
    // Let styles.test.ts, and a test that asks for a stylesheet as text, read the real one (other CSS stays stubbed).
    css: { include: [/styles\.css/, /\.css\?inline$/] },
  },
});
