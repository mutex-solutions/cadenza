// The short code around each file: run by the loader that is in the app, it loads and gives the same as the long one.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { describe, expect, it } from "vitest";
import { shortCode, shortModules } from "./shortModules.js";

const app = path.resolve(import.meta.dirname, "..");
const load = createRequire(import.meta.url);
const config = load(path.join(app, "metro.config.js"));

const HEAD = "__d(function (global, require, _$$_IMPORT_DEFAULT, _$$_IMPORT_ALL, module, exports, _dependencyMap) {";
const file = (...lines) => [HEAD, ...lines.map((l) => `  ${l}`), "});"].join("\n");

describe("the code of one file", () => {
  it("has the numbers of what it loads in place, every word where it was, and no list", () => {
    const long = file("var _a = require(_dependencyMap[0]), _b = _$$_IMPORT_DEFAULT(_dependencyMap[1]);", "exports.c = _a.c;");
    const short = shortCode(long, 7, [12, 345]);
    expect(short).toContain("require(12               ), _b = _$$_IMPORT_DEFAULT(345              );");
    for (const word of ["_b", "exports.c", "_a.c"]) expect(short.indexOf(word)).toBe(long.indexOf(word));
    // Metro puts the number and the list before the last bracket.
    const at = short.lastIndexOf(")");
    const written = `${short.slice(0, at)},7,[12,345]${short.slice(at)}\nnext()`;
    const asked = [];
    let next = 0;
    runInNewContext(written, { __d: (...args) => asked.push(args.slice(1)), next: () => next++ });
    expect(asked).toEqual([[7]]);
    expect(next).toBe(1);
  });

  it.each([
    ["on one line", ['Object.defineProperty(exports, "__esModule", { value: true });', "last();"]],
    ["on three", ["Object.defineProperty(exports, '__esModule', {", "  value: true", "});", "last();"]],
  ])("has the short mark of a file with exports, written %s before", (_, lines) => {
    const short = shortCode(file(...lines), 1, []);
    expect(short).toContain("  exports.__esModule = true;");
    expect(short).not.toContain("defineProperty");
    expect(short.split("\n").indexOf("  last();")).toBe(lines.length);
  });

  it.each([
    ["uses the list in another way", file("load(_dependencyMap[0], _dependencyMap.paths);"), [3]],
    ["loads something that isn't there", file("require(_dependencyMap[0]);"), [null]],
    ["asks for more than the list has", file("require(_dependencyMap[1]);"), [3]],
    ["ends in another way", `${file("require(_dependencyMap[0]);")} more`, [3]],
  ])("keeps its list when it %s", (_, code, ids) => {
    expect(shortCode(code, 1, ids)).toBe(code);
  });
});

// A small app with what the real one has: a default, a whole module, one that isn't made of exports, and a circle.
const FILES = {
  "index.ts": `import two, { one } from "./values"; import * as all from "./values"; import old from "./old"; import { even } from "./even";
globalThis.seen = { one, two, turns: all.turns, old: old.word, even: even(4) };`,
  "values.ts": "export const one = 1; export default 2; export let turns = 0; export function turn() { turns++; }",
  "old.js": 'module.exports = { word: "old" };',
  "even.ts": 'import { odd } from "./odd"; export function even(n) { return n === 0 || odd(n - 1); }',
  "odd.ts": 'import { even } from "./even"; export function odd(n) { return n !== 0 && even(n - 1); }',
};

/** Builds a small app as a release or for developing, and gives its code and how its files looked afterwards. */
async function build(dev, files = FILES, write = config.serializer.customSerializer) {
  const transformOptions = {
    type: "module",
    dev,
    platform: "android",
    experimentalImportSupport: true,
    customTransformOptions: dev ? { engine: "hermes" } : { optimize: "true", engine: "hermes" },
  };
  const { transform } = load(config.transformerPath);
  const dependencies = new Map();
  for (const [name, source] of Object.entries(files)) {
    const getSource = () => Buffer.from(source);
    const made = await transform(config.transformer, app, path.join(app, name), getSource(), transformOptions);
    const loads = made.dependencies.map((data) => {
      const found = Object.keys(files).find((f) => data.name === `./${f.replace(/\.\w+$/, "")}`);
      return [data.data.key, { absolutePath: found && path.join(app, found), data }];
    });
    dependencies.set(path.join(app, name), { path: path.join(app, name), dependencies: new Map(loads), getSource, output: made.output });
  }
  for (const mod of dependencies.values())
    mod.inverseDependencies = new Set(
      [...dependencies.values()].filter((m) => [...m.dependencies.values()].some((d) => d.absolutePath === mod.path)).map((m) => m.path),
    );
  const entry = path.join(app, Object.keys(files)[0]);
  const numbers = new Map();
  const written = await write(
    entry,
    [],
    { dependencies, entryPoints: new Set([entry]), transformOptions },
    {
      dev,
      projectRoot: app,
      serverRoot: app,
      createModuleId: (f) => numbers.get(f) ?? numbers.set(f, numbers.size + 100).get(f),
      getRunModuleStatement: (id) => `__r(${JSON.stringify(id)});`,
      globalPrefix: "",
      runModule: true,
      shouldAddToIgnoreList: () => false,
      processModuleFilter: () => true,
      runBeforeMainModule: [],
      serializerOptions: { usedExports: !dev },
    },
  );
  return { code: written.code ?? written, after: [...dependencies.values()].map((m) => m.output[0].data.code) };
}

/** Runs a built app with the loader that is in the real one, and gives what it left in globalThis.seen. */
function run(code) {
  const cli = createRequire(load.resolve("expo/package.json")).resolve("@expo/cli/package.json");
  const loader = readFileSync(path.join(path.dirname(cli), "build/metro-require/require.js"), "utf8");
  const world = { __DEV__: false, __METRO_GLOBAL_PREFIX__: "" };
  world.global = world;
  runInNewContext(`${loader}\n${code}`, world);
  return world.seen;
}

it("puts a release together that loads and gives the same as before, and leaves the files as Metro wrote them", async () => {
  const { code, after } = await build(false);
  expect(code).not.toContain("_dependencyMap[");
  expect(code).not.toMatch(/defineProperty\(exports, ['"]__esModule/);
  expect(after.join("\n")).toContain("require(_dependencyMap[");

  expect(run(code)).toEqual({ one: 1, two: 2, turns: 0, old: "old", even: true });
});

it("changes nothing while developing", async () => {
  expect((await build(true)).code).toContain("_dependencyMap[");
});

describe("a file with the short mark that is listed whole", () => {
  const VALUES = { "values.ts": "export const one = 1; export const two = 2;" };
  const ALL = 'import * as all from "./values";\n// A line that the build takes out.\n';
  const CJS = 'const all = require("./values");\n\n';

  // The third line of the first file lists them.
  it.each([
    ["Object.keys", { "index.ts": `${ALL}globalThis.seen = Object.keys(all);` }],
    ["Object.values", { "index.ts": `${ALL}globalThis.seen = Object.values(all);` }],
    ["Object.entries", { "index.ts": `${ALL}globalThis.seen = Object.entries(all);` }],
    ["a copy by Object.assign", { "index.ts": `${ALL}globalThis.seen = Object.assign({}, all);` }],
    ["a copy by structuredClone", { "index.ts": `${ALL}globalThis.seen = structuredClone(all);` }],
    ["a copy with all that is said of each name", { "index.ts": `${ALL}globalThis.seen = Object.getOwnPropertyDescriptors(all);` }],
    ["JSON.stringify", { "index.ts": `${ALL}globalThis.seen = JSON.stringify(all);` }],
    ["a spread", { "index.ts": `${ALL}globalThis.seen = { ...all };` }],
    ["for…in", { "index.ts": `${ALL}for (const name in all) globalThis.seen = name;` }],
    ["the rest of a pattern", { "index.ts": `${ALL}const { one, ...rest } = all; globalThis.seen = [one, rest];` }],
    ["another variable", { "index.ts": `${ALL}const same = globalThis.other || all; globalThis.seen = Object.keys(same);` }],
    ["require", { "index.js": `\n\nglobalThis.seen = Object.keys(require("./values"));` }],
    [
      "one of two values",
      { "index.js": `const all = globalThis.other ? globalThis.other : require("./values");\n\nglobalThis.seen = Object.keys(all);` },
    ],
    [
      "the last of a row of values",
      { "index.js": `const all = ((globalThis.n = 1), require("./values"));\n\nglobalThis.seen = Object.keys(all);` },
    ],
    ["a variable set later", { "index.js": `let all;\nall = require("./values");\nglobalThis.seen = Object.keys(all);` }],
    ["a variable set where it is listed", { "index.js": `let all;\n\nglobalThis.seen = Object.keys((all = require("./values")));` }],
    [
      "a value that is waited for",
      {
        "index.js": `async function names() {\n  const all = await require("./values");\n  return Object.keys(all);\n}\nglobalThis.seen = names();`,
      },
    ],
    [
      "a compiler's step around a whole file, which gives it back as it is",
      {
        "index.js": `const all = _interop(require("./values"));\nfunction _interop(e) { return e && e.__esModule ? e : { default: e }; }\nglobalThis.seen = Object.keys(all);`,
      },
    ],
    ["a compiler's copy", { "index.js": `${CJS}globalThis.seen = _extends({}, all); function _extends(a) { return a; }` }],
    [
      "a function beside it",
      { "index.js": `const all = require("./values");\nconst names = (of) =>\n Object.keys(of); globalThis.seen = names(all);` },
    ],
    [
      "a function beside it, with a value for when nothing is given",
      { "index.js": `const all = require("./values");\nconst names = (of = {}) =>\n Object.keys(of); globalThis.seen = names(all);` },
    ],
    [
      "a function of another file",
      {
        "index.ts": `import { names } from "./names"; import * as all from "./values";\n\nglobalThis.seen = names(all);`,
        "names.ts": "export function names(of) { return Object.keys(of); }",
      },
    ],
    [
      "the one function another file gives",
      {
        "index.ts": `import names from "./names"; import * as all from "./values";\n\nglobalThis.seen = names(all);`,
        "names.ts": "export default function names(of) { return Object.keys(of); }",
      },
    ],
    [
      "a name another file gives it",
      { "index.ts": 'import { all } from "./more";\n\nglobalThis.seen = Object.keys(all);', "more.ts": 'export * as all from "./values";' },
    ],
    [
      "the default another file gives it",
      {
        "index.ts": 'import all from "./more";\n\nglobalThis.seen = Object.keys(all);',
        "more.ts": 'import * as values from "./values"; export default values;',
      },
    ],
    [
      "a name given by a file without the mark",
      {
        "index.js": 'const { all } = require("./more");\n\nglobalThis.seen = Object.keys(all);',
        "more.js": 'module.exports = { get all() { return require("./values"); } };',
      },
    ],
    [
      "a name in the list a file without the mark gives",
      {
        "index.js": 'const { all } = require("./more");\n\nglobalThis.seen = Object.keys(all);',
        "more.js": 'module.exports = { all: require("./values") };',
      },
    ],
    [
      "a name another file gives it, read only if the file is there",
      {
        "index.ts": 'import * as more from "./more";\n\nglobalThis.seen = Object.keys(more?.all);',
        "more.ts": 'export * as all from "./values";',
      },
    ],
    [
      "a file that gives only it",
      {
        "index.js": 'const all = require("./more");\n\nglobalThis.seen = Object.keys(all);',
        "more.js": 'module.exports = require("./values");',
      },
    ],
  ])("stops a release, with the place and what to do: %s", async (_, files) => {
    const place = `${path.join(app, Object.keys(files)[0])}:3 lists or copies everything a file exports`;
    const all = { ...files, ...VALUES };
    await expect(build(false, all)).rejects.toThrow(place);
    await expect(build(false, all)).rejects.toThrow("read the names it needs one by one");
    await expect(build(true, all)).resolves.toBeTruthy();
  });

  it.each([
    ["reads by name", { "index.ts": `${ALL}globalThis.seen = [all.one, "two" in all, all["two"]];` }, [1, true, 2]],
    [
      "a name in another file, read by name there",
      { "index.ts": 'import { all } from "./more"; globalThis.seen = all.one;', "more.ts": 'export * as all from "./values";' },
      1,
    ],
    [
      "a default of another file, read by name there",
      {
        "index.ts": 'import all from "./more"; globalThis.seen = all.one;',
        "more.ts": 'import * as values from "./values"; export default values;',
      },
      1,
    ],
    [
      "a file without the mark, which a default import gives whole, with a default of its own",
      {
        "index.ts": 'import plain from "./plain"; globalThis.seen = Object.keys(plain);',
        "plain.js": 'exports.default = require("./values");',
      },
      ["default"],
    ],
    ["a function beside it that reads by name", { "index.js": `${CJS}globalThis.seen = ((of) => ("one" in of ? of.one : of))(all);` }, 1],
    ["a function for later", { "index.js": 'const load = () => require("./values"); globalThis.seen = load().two;' }, 2],
    [
      "all exports handed on as its own",
      {
        "index.ts": 'import { one } from "./more"; globalThis.seen = one;',
        "more.ts": 'export * from "./values"; export const three = 3;',
      },
      1,
    ],
    [
      "a library's own way of handing them on, which knows the mark",
      {
        "index.js": 'globalThis.seen = require("./more").two;',
        "more.js":
          'Object.defineProperty(exports, "__esModule", { value: true });\nvar _all = require("./values");\nObject.keys(_all).forEach(function (key) {\n  if (key === "default" || key === "__esModule") return;\n  exports[key] = _all[key];\n});',
      },
      2,
    ],
    [
      "a library's way of handing them on that writes each into its own exports",
      {
        "index.js": 'globalThis.seen = require("./more").two;',
        "more.js":
          'Object.defineProperty(exports, "__esModule", { value: true });\nvar _all = require("./values");\nObject.keys(_all).forEach(function (key) {\n  if (key !== "default") exports[key] = _all[key];\n});',
      },
      2,
    ],
    [
      "a library's way of handing them on that leaves out what its own exports have",
      {
        "index.js": 'globalThis.seen = require("./more").two;',
        "more.js":
          'Object.defineProperty(exports, "__esModule", { value: true });\nvar _all = require("./values");\nfor (var key in _all) if (key !== "default" && !Object.prototype.hasOwnProperty.call(exports, key)) define(key);\nfunction define(key) { Object.defineProperty(exports, key, { enumerable: true, get: function () { return _all[key]; } }); }',
      },
      2,
    ],
    [
      "a compiler's step that hands all exports on as the file's own",
      {
        "index.js": 'globalThis.seen = require("./more").two;',
        "more.js":
          'Object.defineProperty(exports, "__esModule", { value: true });\n_export_star(require("./values"), exports);\nfunction _export_star(from, to) {\n  Object.keys(from).forEach(function (k) {\n    if (k !== "default" && !Object.prototype.hasOwnProperty.call(to, k)) Object.defineProperty(to, k, { enumerable: true, get: function () { return from[k]; } });\n  });\n  return from;\n}',
      },
      2,
    ],
    [
      "a compiler's step around a whole file, which knows the mark",
      {
        "index.js": `${CJS}function _interop(e) { if (e && e.__esModule) return e; var n = {}; for (var k in e) n[k] = e[k]; return n; }\nglobalThis.seen = _interop(all).one;`,
      },
      1,
    ],
    [
      "a list of a file that isn't made of exports",
      { "index.js": 'globalThis.seen = Object.keys(require("./old")).length;', "old.js": 'module.exports = { word: "old" };' },
      1,
    ],
  ])("goes on with %s", async (_, files, seen) => {
    expect(run((await build(false, { ...files, ...VALUES })).code)).toEqual(seen);
  });

  // Without the check of licences: nobody made these libraries.
  const write = (longMark) => {
    const { customSerializer } = load("expo/metro-config").getDefaultConfig(app).serializer;
    return shortModules({ serializer: { customSerializer } }, longMark).serializer.customSerializer;
  };

  it("goes on with a compiler's step that is a file of its own, and stops when what it gives back is listed", async () => {
    const step = "node_modules/@babel/runtime/helpers/interopRequireDefault.js";
    const files = (last) => ({
      "index.js": `var _step = require("./${step.slice(0, -3)}");\nvar _all = _step(require("./values"));\n${last}`,
      [step]: "module.exports = function (e) { return e && e.__esModule ? e : { default: e }; };",
      ...VALUES,
    });
    expect(run((await build(false, files("globalThis.seen = _all.two;"), write())).code)).toBe(2);
    const place = `${path.join(app, "index.js")}:3 lists or copies everything a file exports`;
    await expect(build(false, files("globalThis.seen = Object.keys(_all);"), write())).rejects.toThrow(place);
  });

  it("goes on when the file is one of those that keep the long mark, which no list shows", async () => {
    const library = "node_modules/some-library/values.js";
    const files = {
      "index.js": `const all = require("./${library.slice(0, -3)}"); globalThis.seen = Object.keys(all);`,
      [library]: 'Object.defineProperty(exports, "__esModule", { value: true });\nexports.one = 1;',
    };
    await expect(build(false, files, write([]))).rejects.toThrow(" add some-library/values.js to LONG_MARK in metro/shortModules.js");
    expect(run((await build(false, files, write(["some-library/values.js"]))).code)).toEqual(["one"]);
  });
});
