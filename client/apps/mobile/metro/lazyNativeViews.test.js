import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { expect, it } from "vitest";
import { FILE, lazyNativeViews } from "./lazyNativeViews.js";

const app = path.join(import.meta.dirname, "..");
const load = createRequire(path.join(app, "package.json"));
const root = path.dirname(load.resolve("react-native/package.json"));
const file = path.join(root, "Libraries/ReactNative/UIManager.js");
const expo = createRequire(load.resolve("expo/package.json"));
const { transformSync } = createRequire(expo.resolve("@expo/metro-config/package.json"))("@babel/core");

/** Runs React Native's own files, as the step Metro runs gives them, over a native side that notes what it is asked. */
function start() {
  const asked = [];
  const native = {
    RN$Bridgeless: true,
    RN$LegacyInterop_UIManager_getConstants: () => ({ ViewManagerNames: ["RCTImageView", "RCTModalHostView"] }),
    RN$LegacyInterop_UIManager_getConstantsForViewManager: (name) => {
      asked.push(name);
      return { Commands: { of: name } };
    },
  };
  const world = { ...native, __DEV__: false, console };
  world.global = world;
  const known = {};
  const other = {
    "../Utilities/Platform": { select: (o) => o.android },
    "../NativeComponent/NativeComponentRegistryUnstable": { unstable_hasComponent: () => true },
    "./FabricUIManager": { getFabricUIManager: () => undefined },
  };
  const get = (from) => (name) => {
    if (!name.startsWith(".")) return createRequire(path.join(root, "package.json"))(name);
    if (other[name]) return { __esModule: true, default: other[name], ...other[name] };
    const at = path.join(path.dirname(from), `${name}.js`);
    return (known[at] ??= run(at));
  };
  const run = (at) => {
    const { code } = transformSync(lazyNativeViews(at, readFileSync(at)).toString(), {
      configFile: false,
      babelrc: false,
      filename: at,
      presets: [load("babel-preset-expo")],
      caller: { name: "metro", platform: "android", engine: "hermes" },
    });
    const module = { exports: {} };
    runInNewContext(`(function (require, module, exports) {${code}\n})`, world)(get(at), module, module.exports);
    return module.exports;
  };
  return { UIManager: run(file).default, asked };
}

it("asks the phone for the description of a native view when it is used, not for all of them as the app starts", () => {
  const { UIManager, asked } = start();
  expect(asked).toEqual([]);
  expect(UIManager.RCTImageView).toEqual({ Commands: { of: "RCTImageView" } });
  expect(UIManager.RCTImageView).toBe(UIManager.RCTImageView);
  expect(asked).toEqual(["RCTImageView"]);
  expect(UIManager.getViewManagerConfig("RCTModalHostView")).toEqual({ Commands: { of: "RCTModalHostView" } });
  // What the file adds itself still comes before what it links to.
  expect(Object.keys(UIManager)).toContain("measure");
  expect(UIManager.hasViewManagerConfig("RCTImageView")).toBe(true);
});

it("leaves every other file alone, and stops the build when React Native changes this one", () => {
  const code = Buffer.from("const a = {\n  ...UIManagerImpl,\n};");
  expect(lazyNativeViews(path.join(app, "App.tsx"), code)).toBe(code);
  expect(() => lazyNativeViews(`/a/node_modules/${FILE}`, Buffer.from("const a = 1;"))).toThrow(/may no longer be needed/);
});

it("is part of the step Metro runs", () => {
  const worker = load("./metro/worker.js");
  expect(() => worker.transform({}, app, `/a/node_modules/${FILE}`, Buffer.from(""), {})).toThrow(/may no longer be needed/);
});
