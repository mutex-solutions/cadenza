// The scripts of the pages for our WebViews lose their comments and indents in a release, and nothing else.
import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { expect, it } from "vitest";
import { pageScripts } from "./pageScripts.js";

const lib = path.join(import.meta.dirname, "../src/lib");
const load = createRequire(path.join(import.meta.dirname, "../package.json"));
const expo = createRequire(load.resolve("expo/package.json"));
const { parseSync, transformSync } = createRequire(expo.resolve("@expo/metro-config/package.json"))("@babel/core");
const same = (_, code) => code;

/** Runs a file of src/lib with the files it imports, each first given to a step of the build. */
function run(name, step, done = {}) {
  const file = path.join(lib, `${name}.ts`);
  const { code } = transformSync(step(file, readFileSync(file)).toString("utf8"), {
    configFile: false,
    babelrc: false,
    filename: file,
    presets: [expo("babel-preset-expo")],
    caller: { name: "metro", platform: "android", engine: "hermes" },
  });
  const module = { exports: {} };
  const get = (from) => (from.startsWith("./") ? (done[from] ??= run(from.slice(2), step, done)) : load(from));
  runInNewContext(`(function (require, module, exports) {${code}\n})`, { console, URL })(get, module, module.exports);
  return module.exports;
}
const page = (step) => run("hostHtml", step).buildHostHtml({ serverUrl: "https://a.example", theme: "dark", key: "k", nonce: "n" });
const scripts = (html) => [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].map(([, script]) => script);
/** What a script does: its tree without places and comments. */
const tree = (script) =>
  JSON.stringify(parseSync(script, { configFile: false, babelrc: false, sourceType: "script" }).program, (key, value) =>
    ["start", "end", "loc", "parenStart", "comments", "leadingComments", "trailingComments", "innerComments"].includes(key)
      ? undefined
      : value,
  );

it("does the same with less text", () => {
  const [before, after] = [page(same), page(pageScripts)];
  expect(scripts(after)).toHaveLength(scripts(before).length);
  expect(scripts(before).length).toBeGreaterThan(3);
  expect(scripts(after).map(tree)).toEqual(scripts(before).map(tree));
  const rest = (html) => html.replace(/<script[^>]*>[\s\S]*?<\/script>/g, "").replace(/\n\s+/g, "\n");
  expect(rest(after)).toBe(rest(before));
  expect(after.length).toBeLessThan(before.length * 0.85);
  expect(scripts(after).join("\n")).not.toMatch(/^\s*\/\/|^[ \t]/m);
});

it("keeps every line after a page's text where it was, and other files as they are", () => {
  const file = path.join(lib, "hostHtml.ts");
  const code = readFileSync(file);
  const at = (text) =>
    text
      .toString("utf8")
      .split("\n")
      .findIndex((l) => l.startsWith("export function buildHostHtml"));
  expect(at(pageScripts(file, code))).toBe(at(code));
  expect(pageScripts(path.join(lib, "bridge.ts"), code)).toBe(code);
  expect(readdirSync(lib).filter((f) => /^host\w*\.ts$/.test(f)).length).toBeGreaterThan(5);
});
