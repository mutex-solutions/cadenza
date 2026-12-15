// Dead-code check for the web workspace: unused files, exports, types and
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
  workspaces: {
    ".": {
      project: ["*.{js,mjs,cjs,ts,css}"],
    },
    "apps/web": {
      entry: ["scripts/*.{ts,mjs}", "src/**/*.test.{ts,tsx}"],
      project: ["src/**/*.{ts,tsx,css}!", "scripts/**/*.{ts,mjs}", ...notTestSupport],
    },
    "apps/mobile": {
      entry: ["App.tsx!", "plugins/*.js!", "modules/*/index.ts!", "src/**/*.test.{ts,tsx}"],
      project: ["*.{ts,tsx,js}!", "src/**/*.{ts,tsx,css}!", "plugins/**/*.js!", "modules/**/*.ts!", ...notTestSupport],
      // app.config.js turns the expo-updates plugin on only when an update
      // URL is configured; the package arrives with expo itself.
      ignoreDependencies: ["expo-updates"],
    },
    "packages/*": {
      entry: ["src/**/*.test.{ts,tsx}"],
      project: ["src/**/*.{ts,tsx,css}!", "!src/**/*.gen.ts", ...notTestSupport],
    },
    "packages/viewer": {
      entry: ["src/iife.ts!", "src/lazy/*-iife.ts!", "scripts/*.mjs", "src/**/*.test.ts"],
      project: ["src/**/*.{ts,css}!", "scripts/**/*.mjs", ...notTestSupport],
    },
    "tools/*": {
      entry: ["src/cli.ts!", "test/**/*.test.ts"],
      project: ["src/**/*.{ts,css}!", "test/**/*.ts"],
    },
    e2e: {
      entry: ["specs/**/*.spec.ts"],
      project: ["src/**/*.{ts,css}", "specs/**/*.ts"],
      // e2e/src/build.ts runs `make` from the repository root to build the server.
      ignoreBinaries: ["make"],
    },
  },
};

export default config;
