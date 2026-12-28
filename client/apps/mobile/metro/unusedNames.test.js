// The names of React Native that are left out, held to the version installed now.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { expect, it } from "vitest";
import { FILE, requireUnused, UNUSED, usesOf, withoutUnused } from "./unusedNames.js";

const load = createRequire(path.join(import.meta.dirname, "../package.json"));
const expo = load.resolve("expo/package.json");
const { transformSync } = createRequire(createRequire(expo).resolve("@expo/metro-config/package.json"))("@babel/core");
const index = path.join(path.dirname(load.resolve("react-native/package.json")), "index.js");
const before = readFileSync(index);
const names = (code) => [...code.toString("utf8").matchAll(/^ {2}get (\w+)\(\)/gm)].map(([, name]) => name);

it("takes the unused names out of React Native's index and leaves the others where they were", () => {
  const after = withoutUnused(index, before);
  expect(names(after)).toEqual(names(before).filter((name) => !UNUSED.includes(name)));
  const lines = (code) => code.toString("utf8").split("\n");
  expect(lines(after)).toHaveLength(lines(before).length);
  expect(lines(after).filter((line, i) => line !== "" && line !== lines(before)[i])).toEqual([]);
  // What is left is still one whole object with working getters.
  const { code } = transformSync(after.toString("utf8"), {
    filename: index,
    configFile: false,
    babelrc: false,
    presets: [createRequire(expo).resolve("babel-preset-expo")],
    caller: { name: "metro", engine: "hermes", platform: "android" },
  });
  const world = { module: { exports: {} }, require: (name) => ({ default: name }), __DEV__: false };
  runInNewContext(code, world);
  expect(world.module.exports.Pressable).toContain("Pressable");
  expect(world.module.exports.Switch).toBeUndefined();
});

it("leaves every other file alone", () => {
  expect(withoutUnused("/app/src/index.js", before)).toBe(before);
});

it("stops when React Native no longer has a name on the list", () => {
  expect(() => withoutUnused(`/x/node_modules/${FILE}`, Buffer.from("module.exports = {};"))).toThrow(/has no Button any more/);
});

const mod = (code, files = ["react/index.js", "react-native/index.js"]) => ({
  path: "/app/new.tsx",
  dependencies: new Map(files.map((file) => [file, { absolutePath: `/x/node_modules/${file}` }])),
  output: [{ data: { code } }],
});
const held = "var _react = require(_dependencyMap[0]); var _rn = require(_dependencyMap[1]); ";

it("stops a release that uses one of them after all", () => {
  expect(() => requireUnused([mod(`${held}(0, _j.jsx)(_rn.Switch, {});`)])).toThrow(/new\.tsx uses Switch of React Native/);
  expect(() => requireUnused([mod(`${held}var { View, Share } = _rn;`)])).toThrow(/uses Share/);
  expect(usesOf(`${held}_rn.Switch; _rn.Button; _rn.Switch`, 1)).toEqual(["Switch", "Button"]);
});

it("lets other uses pass: names that stay, and the same names of other libraries", () => {
  requireUnused([
    mod(`${held}_rn.View; _rn.SwitchRow; _safe.SafeAreaView; var { Share } = _ours;`),
    mod("_ours.Switch", ["our-own/index.js"]),
  ]);
});

it("stops when the build writes the use in a way it can't read", () => {
  expect(() => requireUnused([mod("const rn = load(1); rn.Switch")])).toThrow(/writes it another way now/);
});
