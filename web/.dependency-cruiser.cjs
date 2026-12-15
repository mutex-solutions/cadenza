// Import boundaries of the web workspace (code guidelines §3, ARCHITECTURE.md):
// packages never import apps, apps never import each other, and nobody reaches
// into another package's src/ instead of its entry point.
/** @type {import('dependency-cruiser').IConfiguration} */
module.exports = {
  forbidden: [
    {
      name: "package-imports-app",
      comment: "Packages are shared by the apps; they never import an app. Move the shared code into a package.",
      severity: "error",
      from: { path: "^packages/" },
      to: { path: "^apps/" },
    },
    {
      name: "app-imports-app",
      comment: "Apps never import each other. Move what both need into a package under packages/.",
      severity: "error",
      from: { path: "^apps/([^/]+)/" },
      to: { path: "^apps/", pathNot: "^apps/$1/" },
    },
    {
      name: "deep-import-into-package",
      comment:
        "Import a package by its name (@cadenza/core), never a file inside its src/. Export what you need from its index.ts (or its exports map, for a stylesheet).",
      severity: "error",
      from: { path: "^(apps|packages)/([^/]+)/" },
      to: {
        path: "^packages/[^/]+/src/",
        pathNot: ["^$1/$2/", "^packages/[^/]+/src/index\\.ts$", "^packages/ui-web/src/ui\\.css$", "^packages/core/src/test/library\\.ts$"],
      },
    },
    {
      name: "core-imports-ui",
      comment: "@cadenza/core has no DOM and no React, so web and phone can share it. Keep UI code in the apps or a UI package.",
      severity: "error",
      from: { path: "^packages/core/" },
      to: { path: "(^|/)node_modules/(react|react-dom|react-native)/" },
    },
    {
      name: "core-imports-package",
      comment: "@cadenza/core sits at the bottom: it imports no other workspace package.",
      severity: "error",
      from: { path: "^packages/core/" },
      to: { path: "^packages/", pathNot: "^packages/core/" },
    },
    {
      name: "viewer-imports-package",
      comment: "@cadenza/viewer builds on @cadenza/core and @cadenza/tokens only.",
      severity: "error",
      from: { path: "^packages/viewer/" },
      to: { path: "^packages/", pathNot: "^packages/(viewer|core|tokens)/" },
    },
    {
      name: "leaf-imports-package",
      comment: "@cadenza/tokens, keys and strings sit at the bottom with core: they import no other workspace package.",
      severity: "error",
      from: { path: "^packages/(tokens|keys|strings)/" },
      to: { path: "^packages/", pathNot: "^packages/$1/" },
    },
    {
      name: "ui-web-imports-package",
      comment: "@cadenza/ui-web builds on core, tokens, keys and strings only.",
      severity: "error",
      from: { path: "^packages/ui-web/" },
      to: { path: "^packages/", pathNot: "^packages/(ui-web|core|tokens|keys|strings)/" },
    },
    {
      name: "no-circular",
      comment: "Circular imports make load order matter and hide a missing module. Extract the shared part.",
      severity: "error",
      from: {},
      to: { circular: true },
    },
    {
      name: "not-to-unresolvable",
      comment: "This import doesn't resolve: a typo, or a dependency missing from package.json.",
      severity: "error",
      from: {},
      to: { couldNotResolve: true },
    },
  ],
  options: {
    doNotFollow: { path: "node_modules" },
    exclude: { path: "(^|/)(node_modules|dist|\\.expo|mobile/android|mobile/ios)/" },
    tsPreCompilationDeps: true,
    combinedDependencies: true,
    enhancedResolveOptions: {
      exportsFields: ["exports"],
      conditionNames: ["import", "require", "node", "default", "types"],
      extensions: [".ts", ".tsx", ".js", ".mjs", ".cjs", ".json", ".d.ts"],
      mainFields: ["module", "main", "types"],
    },
  },
};
