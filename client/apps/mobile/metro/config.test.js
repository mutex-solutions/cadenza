// Check the settings Expo actually loads, independently of the rules they are meant to install.
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { expect, it } from "vitest";

const load = createRequire(import.meta.url);
const app = path.resolve(import.meta.dirname, "..");
const file = path.join(app, "metro.config.js");
const config = existsSync(file) ? load(file) : load("expo/metro-config").getDefaultConfig(app);

it("builds the app with the direct import worker", () => {
  expect(config.transformerPath).toBe(path.join(app, "metro/worker.js"));
});

it("carries the licences of the app's own parts as a file, and none of the server's", () => {
  expect(config.resolver.assetExts).toContain("txt");
  const text = readFileSync(path.join(app, "assets/licences.txt"), "utf8");
  const parts = [
    "npm react-native@",
    "npm expo@",
    "npm @codemirror/view@",
    "android com.facebook.react:react-android@",
    "native Hermes\n",
    "ios SDWebImage\n",
    "icons Lucide\n",
  ];
  expect(parts.filter((part) => !text.includes(`\n${part}`))).toEqual([]);
  expect(/^go /m.test(text)).toBe(false);
});

it("builds no app with a package whose licence it doesn't show, except while developing", () => {
  const root = path.dirname(path.dirname(load.resolve("vitest/package.json")));
  const file = path.join(root, "vitest/dist/index.js");
  const build = (dev) =>
    config.serializer.customSerializer(
      "index.ts",
      [],
      { dependencies: new Map([[file, {}]]), transformOptions: {}, entryPoints: new Set() },
      { dev },
    );
  expect(() => build(false)).toThrow(/no licence for vitest@/);
  // It goes on to write the code, which this made-up app has none of.
  expect(() => Promise.resolve(build(true)).catch(() => {})).not.toThrow();
});

it.each([
  ["react-native-svg/src/lib/extract/extractTransform.ts", "react-native-svg/src/lib/extract/transform.js", "svgTransform.js"],
  ["react-native-svg/src/lib/extract/extractTransform.ts", "react-native-svg/src/lib/extract/transformToRn.js", "svgTransform.js"],
  ["react-native/Libraries/Core/polyfillPromise.js", "react-native/Libraries/Promise.js", "engineHasIt.js"],
  ["react-native/Libraries/Core/setUpRegeneratorRuntime.js", "regenerator-runtime/runtime.js", "engineHasIt.js"],
])("when %s asks for %s the app gets %s", (from, target, replacement) => {
  const installed = (name) => path.join(app, "node_modules", name);
  const context = { originModulePath: installed(from), resolveRequest: () => ({ type: "sourceFile", filePath: installed(target) }) };
  const resolve = config.resolver.resolveRequest ?? context.resolveRequest;
  expect(resolve(context, target, "android").filePath).toBe(path.join(app, "metro/empty", replacement));
});
