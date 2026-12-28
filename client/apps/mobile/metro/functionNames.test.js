// The app's code carries no names of functions (functionNames.js): the compiler step is run for real, on a small file.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import appJson from "../app.json";
import { FLAGS, leaveNamesOut } from "./functionNames.js";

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

  it("doesn't copy a small function into every place that calls it", async () => {
    const calls = Array.from({ length: 40 }, (_, i) => `globalThis.a${i} = sum(globalThis.b${i}, globalThis.c${i});`).join("\n");
    const module = (body) => `(function () { ${body} })();`;
    const sum = "function sum(a, b) { return a.one * b.two + a.three * b.four - a.five * b.six; }";
    const { hbc } = await compile(module(`${sum}\n${calls}`));
    const { hbc: alone } = await compile(module(calls));
    // Forty calls, one body: hardly more than the calls alone.
    expect(hbc.length - alone.length).toBeLessThan(400);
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
  it("gets the same flags from outside, and nothing of it is in the native project", () => {
    expect(readFileSync(path.join(import.meta.dirname, "function-names.gradle"), "utf8")).toContain(
      `def added = ${JSON.stringify(FLAGS).replace(",", ", ")}`,
    );
    expect(JSON.stringify(appJson.expo.plugins)).not.toContain("function-names");
  });
});
