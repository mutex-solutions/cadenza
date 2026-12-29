// Check the settings Expo actually loads, independently of the rules they are meant to install.
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { expect, it } from "vitest";

const load = createRequire(import.meta.url);
const app = path.resolve(import.meta.dirname, "..");
const file = path.join(app, "metro.config.js");
const config = existsSync(file) ? load(file) : load("expo/metro-config").getDefaultConfig(app);

// Expo reads these options after loading metro.config.js, for both export and export:embed.
const expo = path.dirname(load.resolve("expo/package.json"));
const { getMetroDirectBundleOptions } = load(
  load.resolve("@expo/cli/build/src/start/server/middleware/metroOptions.js", { paths: [expo] }),
);

it.each(["android", "ios"])("leaves unused exports out of %s releases only", (platform) => {
  const bundle = (mode) => getMetroDirectBundleOptions({ platform, mode, engine: "hermes", mainModuleName: "index" });
  const release = bundle("production");
  expect(release.customTransformOptions.optimize).toBe(true);
  expect(release.serializerOptions.usedExports).toBe(true);
  expect(bundle("development").serializerOptions.usedExports).toBeFalsy();
});

// Run both of Expo's steps on a one-module app. An exported value that changes must still have a getter.
async function releaseCode(source) {
  const entry = path.join(app, "index.ts");
  const transformOptions = {
    type: "module",
    dev: false,
    platform: "android",
    experimentalImportSupport: true,
    customTransformOptions: { optimize: "true", engine: "hermes" },
  };
  const getSource = () => Buffer.from(source);
  const { output } = await load(config.transformerPath).transform(config.transformer, app, entry, getSource(), transformOptions);
  const mod = { path: entry, dependencies: new Map(), inverseDependencies: new Set(), getSource, output };
  const graph = { dependencies: new Map([[entry, mod]]), entryPoints: new Set([entry]), transformOptions };
  await config.serializer.customSerializer(entry, [], graph, {
    dev: false,
    projectRoot: app,
    serverRoot: app,
    createModuleId: () => 0,
    shouldAddToIgnoreList: () => false,
    processModuleFilter: () => true,
    runBeforeMainModule: [],
    serializerOptions: { usedExports: true },
  });
  const values = {};
  runInNewContext(mod.output[0].data.code, { __d: (factory) => factory({}, null, null, null, {}, values) });
  return values;
}

it("uses a plain export for a fixed value but keeps a getter for a changing one", async () => {
  const fixed = await releaseCode("export const count = 1;");
  expect(Object.getOwnPropertyDescriptor(fixed, "count")).toMatchObject({ value: 1 });
  const changing = await releaseCode("export let count = 1; export function add() { count++; }");
  changing.add();
  expect(changing.count).toBe(2);
});

it("keeps circular imports and React Native's lazy components live", () => {
  const { fixedModules } = load("./fixedExports.js");
  const modules = new Map();
  function add(file, name) {
    const dep = { absolutePath: name, data: { name } };
    modules.set(file, { path: file, dependencies: new Map([[name, dep]]), output: [] });
  }
  add("File", "Directory");
  add("Directory", "Paths");
  add("Paths", "File");
  add("screen", "react-native");
  add("disk", "File");
  expect([...fixedModules(modules).keys()]).toEqual(["disk"]);
});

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

// Each step has tests of its own. This holds the build to calling them, in releases only.
it.each([
  ["parts of React Native nobody uses", () => load.resolve("react-native"), /get TouchableOpacity/],
  ["large letter patterns", () => path.join(app, "../../packages/app-state/src/artifact/cadenzaFileName.ts"), /\/\[\\p\{L\}/],
  ["loops over React's pairs", () => path.join(app, "src/features/artifact/CommentSheet.tsx"), /\[\w*, \w+\] = \(0, _react\.useState/],
  ["comments of the viewer page's scripts", () => path.join(app, "src/lib/hostLook.ts"), /\/\/ The app's light or/],
])("leaves %s out of a release, and keeps them while developing", async (_, find, what) => {
  const file = find();
  const build = async (dev) => {
    const options = { type: "module", dev, platform: "android", customTransformOptions: { engine: "hermes" } };
    const { output } = await load(config.transformerPath).transform(
      config.transformer,
      app,
      path.relative(app, file),
      readFileSync(file),
      options,
    );
    return output[0].data.code;
  };
  expect(await build(true)).toMatch(what);
  expect(await build(false)).not.toMatch(what);
});
