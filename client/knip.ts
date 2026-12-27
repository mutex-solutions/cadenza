// Dead-code check for the client workspace: unused files, exports, types and
// dependencies. `pnpm lint:dead` runs it twice: once over everything, once in
// production mode (`!` patterns), where code reached only from tests counts as
// unused. An export kept only for its test is tagged `@internal`.
import type { KnipConfig } from "knip";

// Stylesheets pull fonts in with `@import "<package>/<file>.css"`; turn those
// into imports so the font packages count as used.
const cssImports = (text: string): string =>
  [...text.matchAll(/@import\s+["']([^"']+)["']/g)].map(([, from]) => `import "${from}";`).join("\n");

// Test-only modules (fakes, fixtures, render helpers) are not part of a build.
const notTestSupport = ["!src/**/test/**!", "!src/**/fixtures.ts!", "!src/**/*.fake.ts!"];

const config: KnipConfig = {
  compilers: { css: cssImports },
  ignoreIssues: {
    // Generated from the spec: it mirrors the whole API, used here or not.
    "packages/app-transport/src/api.gen.ts": ["exports", "types"],
    // Generated too: the calls about keys for agents. No app makes them yet.
    "packages/app-transport/src/api.keys.gen.ts": ["exports", "types"],
    // Keys for agents are unfinished and switched off. Until their screens are
    // written these stand unused; remove the lines then.
    "packages/key-card/src/*.ts": ["exports", "types", "files"],
    "packages/app-state/src/keys/*.ts": ["exports", "types", "files"],
    "apps/*/src/features/keys/{KeyCard,KeyReceipt,PairHelper}.tsx": ["exports", "files"],
    "apps/*/src/features/keys/slots.ts": ["types"],
    // The phone reaches it by require (features/keys/switch.ts), which knip
    // doesn't read the names of.
    "apps/mobile/src/features/keys/KeySettings.tsx": ["exports"],
    // The viewer's public API: viewer.js exposes it as the CadenzaViewer
    // global, which the phone's WebView page calls outside this graph.
    "packages/viewer/src/core.ts": ["exports", "types"],
    "packages/viewer/src/types.ts": ["types"],
    // Fakes and fixtures that packages publish for other workspaces' tests.
    "packages/*/src/test/**": ["exports", "types"],
  },
  workspaces: {
    ".": {
      project: ["*.{js,mjs,cjs,ts,css}"],
    },
    "apps/web": {
      // The scripts generate files the build ships (token CSS, icons, the viewer copy).
      entry: ["scripts/*.{ts,mjs}!", "src/**/*.test.{ts,tsx}"],
      project: ["src/**/*.{ts,tsx,css}!", "scripts/**/*.{ts,mjs}!", ...notTestSupport],
    },
    "apps/mobile": {
      // metro/ is what metro.config.js uses: production mode doesn't follow a config file, and metro/empty/ is named by path.
      entry: [
        "App.tsx!",
        "metro/**/!(*.test).js!",
        "plugins/*.js!",
        "modules/*/index.ts!",
        "src/**/*.test.{ts,tsx}",
        "metro/*.test.js",
        "scripts/native-side.mjs",
        "scripts/*.test.js",
        "licences/*.mjs",
        "licences/*.test.js",
      ],
      project: ["*.{ts,tsx,js}!", "metro/**/*.js!", "src/**/*.{ts,tsx,css}!", "plugins/**/*.js!", "modules/**/*.ts!", ...notTestSupport],
      // expo-updates works natively from its app.json settings; no code
      // imports it. expo-font is
      // used only as the app.json config plugin that embeds the bundled fonts,
      // which production mode cannot see (only a test reads app.json).
      // @expo/metro-config and @babel/core are Expo's own: metro/ takes the ones the installed Expo brings.
      ignoreDependencies: ["expo-updates", "expo-font", "@expo/metro-config", "@babel/core"],
    },
    "packages/*": {
      // The packages are private to this workspace: an export no app or
      // package imports is dead, even on a package's entry point.
      includeEntryExports: true,
      entry: ["src/**/*.test.{ts,tsx}"],
      project: ["src/**/*.{ts,tsx,css}!", "!src/**/*.gen.ts", ...notTestSupport],
    },
    // The libraries that check and seal a request for a key. No file imports them
    // until those parts are written; remove the line then.
    "packages/key-card": {
      includeEntryExports: true,
      entry: ["src/**/*.test.{ts,tsx}"],
      project: ["src/**/*.{ts,tsx,css}!", ...notTestSupport],
      ignoreDependencies: ["@hpke/*", "@noble/*"],
    },
    "packages/viewer": {
      includeEntryExports: true,
      entry: ["src/iife.ts!", "src/page-iife.ts!", "src/lazy/*-iife.ts!", "scripts/*.mjs", "src/**/*.test.ts"],
      project: ["src/**/*.{ts,css}!", "scripts/**/*.mjs", ...notTestSupport],
    },
    // The pages around the editor come later: until then its entry points
    // (the web interface, the phone bridge, the chunk list) stand as entries.
    "packages/note-editor": {
      entry: ["src/phone/main.ts!", "scripts/*.mjs", "e2e/*.spec.ts", "src/**/*.test.ts"],
      project: ["src/**/*.{ts,css}!", "scripts/**/*.mjs", "e2e/**/*.ts", ...notTestSupport],
    },
    // The push relay deploys on its own (Cloudflare Workers); dev.ts runs it locally.
    "services/*": {
      entry: ["src/index.ts!", "src/dev.ts!", "test/**/*.test.ts"],
      project: ["src/**/*.{ts,css}!", "test/**/*.ts"],
    },
    "tools/*": {
      entry: ["src/cli.ts!", "test/**/*.test.ts"],
      project: ["src/**/*.{ts,css}!", "test/**/*.ts"],
    },
    e2e: {
      // seed-stack.ts is run by scripts/modes/*.sh to seed a mode's stack, old-tab.ts and
      // old-editor.ts by scripts/upgrade-rehearsal.sh.
      entry: [
        "specs/**/*.spec.ts",
        "src/{ui,perf,together}/*.spec.ts",
        "src/{ui,perf,together}/playwright.config.ts",
        "src/modes/seed-stack.ts",
        "src/rehearsal/old-tab.ts",
        "src/rehearsal/old-editor.ts",
      ],
      project: ["src/**/*.{ts,css}", "specs/**/*.ts"],
      // e2e/src/build.ts runs `make` from the repository root to build the server.
      ignoreBinaries: ["make"],
    },
  },
};

export default config;
