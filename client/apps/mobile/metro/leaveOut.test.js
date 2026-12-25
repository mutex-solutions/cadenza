import { existsSync, readFileSync, realpathSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { LEFT_OUT, leaveOut } from "./leaveOut.js";

const app = path.join(import.meta.dirname, "..");
const load = createRequire(path.join(app, "package.json"));
/** The full path of a package's file as installed here, also when the package doesn't offer it by name. */
const installed = (file) => {
  const [, name = "", inside = ""] = /^((?:@[^/]+\/)?[^/]+)\/(.+)$/.exec(file) ?? [];
  const near = [app, realpathSync(path.join(app, "node_modules/react-native"))];
  const root = near.map((from) => path.join(from, from === app ? "node_modules" : "..", name)).find(existsSync) ?? "";
  return path.join(realpathSync(root), inside);
};
const elsewhere = path.join(app, "src/ui/Icon.tsx");
const resolve = leaveOut({ resolver: {} }).resolver.resolveRequest;
const ask = (from, filePath) => {
  const context = { originModulePath: from, resolveRequest: () => ({ type: "sourceFile", filePath }) };
  return resolve(context, "any", "android").filePath;
};

describe("code left out of the phone app", () => {
  it.each(LEFT_OUT)("$file is still asked for by $from, and is left out", (rule) => {
    const [file, from] = [installed(rule.file), installed(rule.from)];
    expect(existsSync(file), "the library moved it: change or remove the rule").toBe(true);
    const name = path.basename(rule.file, ".js");
    expect(readFileSync(from, "utf8")).toMatch(new RegExp(`(from |require\\()['"][^'"]*\\b${name}['"]`));
    expect(ask(from, file)).toBe(path.join(app, "metro/empty", rule.instead));
  });

  it.each(LEFT_OUT)("$file stays for anyone else who asks", (rule) => {
    expect(ask(elsewhere, installed(rule.file))).toBe(installed(rule.file));
  });

  it("leaves every other file as it was found", () => {
    const from = installed("react-native-svg/src/lib/extract/extractTransform.ts");
    expect(ask(from, elsewhere)).toBe(elsewhere);
  });

  // -- Drawing --

  it("says so when the app draws an svg with a transform text after all", () => {
    const { parse } = load("./metro/empty/svgTransform.js");
    expect(() => parse("rotate(45)")).toThrow(/leaves out react-native-svg's transform text/);
  });

  // -- What the engine has itself --

  // React Native's own check decides: with an engine like Hermes it never loads what is left out, on any other it fails at once.
  it.each([
    ["Promise", "react-native/Libraries/Core/polyfillPromise.js"],
    ["generators", "react-native/Libraries/Core/setUpRegeneratorRuntime.js"],
  ])("%s come from the engine: React Native loads its own only when a check of the engine fails", (_what, file) => {
    const code = readFileSync(installed(file), "utf8");
    expect(code).toMatch(/HermesInternal\?\.hasPromise|if \(!hasNativeGenerator\)/);
    expect(() => load("./metro/empty/engineHasIt.js")).toThrow(/needs an engine that has them/);
  });
});
