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
      comment: "Import a package by its name (@cadenza/core), never a file inside its src/. Export what you need from its index.ts.",
      severity: "error",
      from: { path: "^(apps|packages)/([^/]+)/" },
      to: { path: "^packages/[^/]+/src/", pathNot: ["^$1/$2/", "^packages/[^/]+/src/index\\.ts$"] },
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
      name: "service-imports-workspace",
      comment: "Services (the push relay) deploy on their own: they import nothing from the apps or packages.",
      severity: "error",
      from: { path: "^services/([^/]+)/" },
      to: { path: "^(apps|packages|tools)/" },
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
    exclude: { path: "(^|/)(node_modules|dist|\\.expo|android/android|android/ios)/" },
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
