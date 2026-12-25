// Check the settings Expo actually loads, independently of the rules they are meant to install.
import { existsSync } from "node:fs";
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
