// The app's code carries no names of functions (functionNames.js): the compiler step is run for real, on a small file.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import appJson from "../app.json";
import plugin from "../plugins/function-names.js";
import { FLAG, leaveNamesOut } from "./functionNames.js";

const app = path.join(import.meta.dirname, "..");
const load = createRequire(import.meta.url);
/** Expo's own function that turns the app's JavaScript into the code a phone gets. */
const expo = path.dirname(load.resolve("expo/package.json"));
const { buildHermesBundleAsync } = load(load.resolve("@expo/metro-config/build/serializer/exportHermes.js", { paths: [expo] }));
const compile = (code) => buildHermesBundleAsync({ projectRoot: app, code, map: null, minify: true, filename: "app.js" });
const code = "globalThis.kept = { word: function sentToNobody(a) { return a.shownWord; } };";
const before = process.env.REACT_NATIVE_OVERRIDE_HERMES_DIR;

describe.skipIf(process.platform === "win32")("an export for updates over the air", () => {
  beforeAll(() => {
    delete process.env.REACT_NATIVE_OVERRIDE_HERMES_DIR;
  });
  afterAll(() => {
    if (before === undefined) delete process.env.REACT_NATIVE_OVERRIDE_HERMES_DIR;
    else process.env.REACT_NATIVE_OVERRIDE_HERMES_DIR = before;
  });

  it("carries a function's name before metro.config.js is loaded, and none after", async () => {
    expect((await compile(code)).hbc.includes("sentToNobody")).toBe(true);
    load("../metro.config.js");
    const { hbc } = await compile(code);
    expect(hbc.includes("sentToNobody")).toBe(false);
    expect(hbc.includes("shownWord")).toBe(true);
  });

  it("stops with the compiler's own message when the code is broken", () => {
    const dir = mkdtempSync(path.join(tmpdir(), "names-"));
    try {
      const file = path.join(dir, "broken.js");
      writeFileSync(file, "const = 1;");
      const step = path.join(app, "metro/hermes/build/bin/hermesc");
      expect(() => execFileSync(step, ["-emit-binary", "-out", `${file}.hbc`, file], { stdio: "pipe" })).toThrow(/error:/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});

it("leaves a compiler folder someone chose, and Windows, as they are", () => {
  const chosen = { REACT_NATIVE_OVERRIDE_HERMES_DIR: "/mine" };
  leaveNamesOut({}, chosen, "linux");
  expect(chosen.REACT_NATIVE_OVERRIDE_HERMES_DIR).toBe("/mine");
  const windows = {};
  leaveNamesOut({}, windows, "win32");
  expect(windows).toEqual({});
});

describe("the Android build", () => {
  const gradle = 'react {\n    // hermesFlags = ["-O", "-output-source-map"]\n}\n';

  it("gives the compiler the flag beside React Native's own two, once", () => {
    expect(appJson.expo.plugins).toContain("./plugins/function-names.js");
    const out = plugin.setHermesFlags(gradle);
    expect(out).toBe(`react {\n    hermesFlags = ["-O", "-output-source-map", "${FLAG}"]\n}\n`);
    expect(plugin.setHermesFlags(out)).toBe(out);
  });

  it("stops when the template no longer names the flags, and when React Native's own are others", () => {
    expect(() => plugin.setHermesFlags("react {\n}\n")).toThrow(/default flags/);
    const reactNative = path.dirname(load.resolve("react-native/package.json"));
    const settings = load.resolve("@react-native/gradle-plugin/package.json", { paths: [reactNative] });
    const kotlin = "react-native-gradle-plugin/src/main/kotlin/com/facebook/react/ReactExtension.kt";
    expect(readFileSync(path.join(path.dirname(settings), kotlin), "utf8")).toContain('listOf("-O", "-output-source-map")');
  });
});
