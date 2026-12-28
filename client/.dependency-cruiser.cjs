// Import boundaries of the client workspace (ARCHITECTURE.md):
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
      name: "phone-imports-web-entry",
      comment:
        "The phone's bundler takes in every file an entry names. @cadenza/app-state/web holds what only the web app uses: export from index.ts what the phone needs too.",
      severity: "error",
      from: { path: "^apps/mobile/" },
      to: { path: "^packages/app-state/src/web\\.ts$" },
    },
    {
      name: "phone-page-imports-whole-package",
      comment:
        "The browser tests load the phone's page (lib/host*.ts, lib/bridge.ts) by itself, and Node 24.23 stops at a package's index. Import types, or an entry of its own such as @cadenza/app-state/mentionPattern.",
      severity: "error",
      from: { path: "^apps/mobile/src/lib/(host[^/]*|bridge)\\.ts$", pathNot: "\\.test\\.ts$" },
      to: { path: "^packages/[^/]+/src/index\\.ts$", dependencyTypesNot: ["type-only"] },
    },
    {
      name: "deep-import-into-package",
      comment:
        "Import a package by its name (@cadenza/app-state), never a file inside its src/. Export what you need from its index.ts, or add an entry to its exports map (a stylesheet, the generated API types, test fakes).",
      severity: "error",
      from: { path: "^(apps|packages)/([^/]+)/" },
      to: {
        path: "^packages/[^/]+/src/",
        pathNot: [
          "^$1/$2/",
          "^packages/[^/]+/src/index\\.ts$",
          "^packages/ui-web/src/ui\\.css$",
          "^packages/app-transport/src/api\\.gen\\.ts$",
          "^packages/app-transport/src/api\\.later\\.gen\\.ts$",
          "^packages/app-transport/src/client\\.ts$",
          "^packages/app-transport/src/api\\.keys\\.gen\\.ts$",
          "^packages/app-transport/src/test/fakes\\.ts$",
          "^packages/tokens/src/look\\.ts$",
          "^packages/tokens/src/color\\.ts$",
          "^packages/strings/src/screens/noteEditor\\.ts$",
          "^packages/strings/src/screens/agentKeys\\.ts$",
          "^packages/strings/src/screens/libraryNews\\.ts$",
          "^packages/app-state/src/web\\.ts$",
          "^packages/app-state/src/sharing/mentionPattern\\.ts$",
          "^packages/app-state/src/library/drawingNotice\\.ts$",
          "^packages/app-state/src/keys/(calls|card|receipt|switch)\\.ts$",
          "^packages/app-state/src/test/library(Rows)?\\.ts$",
          "^packages/key-card/src/seal\\.ts$",
          "^packages/key-card/src/test/(helper|stories|trusting)\\.ts$",
          "^packages/app-state/src/test/png\\.ts$",
          "^packages/app-state/src/test/noteServer\\.ts$",
          "^packages/app-state/src/test/nameServer\\.ts$",
          "^packages/app-state/src/test/links\\.ts$",
          "^packages/app-state/src/test/mentions\\.ts$",
          "^packages/note-editor/src/chunks\\.ts$",
          "^packages/viewer/src/markdown\\.ts$",
          "^packages/note-editor/src/phone/bridge\\.ts$",
        ],
      },
    },
    {
      name: "app-packages-import-ui",
      comment:
        "@cadenza/app-transport and @cadenza/app-state have no DOM and no React, so web and phone can share them. Keep UI code in the apps or a UI package.",
      severity: "error",
      from: { path: "^packages/app-(transport|state)/" },
      to: { path: "(^|/)node_modules/(react|react-dom|react-native)/" },
    },
    {
      name: "transport-imports-package",
      comment: "@cadenza/app-transport sits at the bottom: it imports no other workspace package.",
      severity: "error",
      from: { path: "^packages/app-transport/" },
      to: { path: "^packages/", pathNot: "^packages/app-transport/" },
    },
    {
      name: "state-imports-package",
      comment: "@cadenza/app-state builds on @cadenza/app-transport only.",
      severity: "error",
      from: { path: "^packages/app-state/" },
      to: { path: "^packages/", pathNot: "^packages/app-(state|transport)/" },
    },
    {
      name: "viewer-imports-package",
      comment: "@cadenza/viewer builds on @cadenza/app-transport, @cadenza/app-state, @cadenza/tokens and @cadenza/strings only.",
      severity: "error",
      from: { path: "^packages/viewer/" },
      to: { path: "^packages/", pathNot: "^packages/(viewer|app-transport|app-state|tokens|strings)/" },
    },
    {
      name: "leaf-imports-package",
      comment: "@cadenza/tokens, keys and strings sit at the bottom with app-transport: they import no other workspace package.",
      severity: "error",
      from: { path: "^packages/(tokens|keys|strings)/" },
      to: { path: "^packages/", pathNot: "^packages/$1/" },
    },
    {
      name: "ui-web-imports-package",
      comment: "@cadenza/ui-web builds on app-transport, app-state, tokens, keys and strings only.",
      severity: "error",
      from: { path: "^packages/ui-web/" },
      to: { path: "^packages/", pathNot: "^packages/(ui-web|app-transport|app-state|tokens|keys|strings)/" },
    },
    {
      name: "note-editor-imports-package",
      comment: "@cadenza/note-editor builds on @cadenza/tokens and @cadenza/strings only.",
      severity: "error",
      from: { path: "^packages/note-editor/" },
      to: { path: "^packages/", pathNot: "^packages/(note-editor|tokens|strings)/" },
    },
    {
      name: "key-card-imports-package",
      comment: "@cadenza/key-card builds on @cadenza/app-transport only.",
      severity: "error",
      from: { path: "^packages/key-card/" },
      to: { path: "^packages/", pathNot: "^packages/(key-card|app-transport)/" },
    },
    {
      name: "keys-only-from-their-screens",
      comment:
        "Keys for agents are switched off: their packages and words load only with the screens in features/keys, which features/keys/switch.ts loads. Nothing else may bring them into an app's first load.",
      severity: "error",
      from: {
        path: "^(apps|packages)/",
        pathNot:
          "^(apps/[^/]+/src/features/keys/|packages/key-card/|packages/app-state/src/keys/(calls|card|receipt)\\.|packages/strings/src/screens/agentKeys\\.)",
      },
      to: {
        path: "^packages/(key-card/|strings/src/screens/agentKeys\\.ts$|app-state/src/keys/(calls|card|receipt)\\.ts$|app-transport/src/api\\.keys\\.gen\\.ts$)",
      },
    },
    {
      name: "key-test-tools-only-in-tests",
      comment:
        "The stand-ins under key-card/src/test check no signature and seal nothing, and an app's own under src/test may unlock without asking. No app may reach them.",
      severity: "error",
      from: { path: "^(apps|packages)/", pathNot: "(\\.(test|fake)\\.tsx?$|/test/)" },
      to: { path: "^(packages/key-card|apps/[^/]+)/src/test/" },
    },
    {
      name: "phone-imports-sealing",
      comment:
        "The phone can't open the field for a key before a build of the app brings the parts for it (features/keys/phone.ts). Until then the sealing library would only make its code larger, past its limit. The build that brings them takes this rule out.",
      severity: "error",
      from: { path: "^apps/mobile/", pathNot: "(\\.test\\.tsx?$|/test/)" },
      to: { path: "^packages/key-card/src/seal\\.ts$", reachable: true },
    },
    {
      name: "service-imports-workspace",
      comment: "Services (the push relay) deploy on their own: they import nothing from the apps, packages or tools.",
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
      // A file as text ("?inline", "?raw") is Vite's to resolve: a wrong name fails its test.
      to: { couldNotResolve: true, pathNot: "(\\.css\\?inline|/THIRD_PARTY_LICENSES\\?raw)$" },
    },
  ],
  options: {
    doNotFollow: { path: "node_modules" },
    exclude: { path: "(^|/)(node_modules|dist|\\.expo|mobile/android|mobile/ios)/" },
    tsPreCompilationDeps: true,
    combinedDependencies: true,
    enhancedResolveOptions: {
      exportsFields: ["exports"],
      conditionNames: ["import", "require", "node", "default", "types", "development", "production"],
      extensions: [".ts", ".tsx", ".js", ".mjs", ".cjs", ".json", ".d.ts"],
      mainFields: ["module", "main", "types"],
    },
  },
};
