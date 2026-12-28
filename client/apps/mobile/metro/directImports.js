// Imports from the index of @cadenza/app-state, pointed at the files that hold the names while the app is built.
// The index has a small function for each of its names, and the phone's one file of code would carry them all (about 23 KB).
// Our source keeps importing from the package. Only whole import lines change, and each keeps its number of lines, so an
// error still names the right line. An import this doesn't understand stays as it is: larger, never wrong.
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");

// Expo's own reader of code: it tells an import from a line of text that looks like one.
const expo = path.dirname(require.resolve("expo/package.json"));
const metroConfig = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { parseSync } = require(require.resolve("@babel/core", { paths: [metroConfig] }));

const PACKAGE = "@cadenza/app-state";
const src = path.join(__dirname, "../../../packages/app-state/src");

const EXPORTS = /^export \{([^{}]*)\} from "(\.\/[^"]+)";$/gm;
// A part of the index that has a file of its own.
const PARTS = /^export \* from "(\.\/[^"]+\/index\.ts)";$/gm;
const IMPORTS = new RegExp(`^import \\{([^{}]*)\\} from "${PACKAGE}";$`, "gm");

/** The names between the braces: what each is called there and what it becomes. Types are left out, they are no code. */
function names(list) {
  return list
    .split(",")
    .map((s) => s.trim())
    .filter((s) => s && !s.startsWith("type "))
    .map((s) => {
      const [there, here = there] = s.split(/\s+as\s+/);
      return { there, here };
    });
}

/** The index and its parts, each a file with lines of names. */
function indexes(file = path.join(src, "index.ts")) {
  const parts = [...fs.readFileSync(file, "utf8").matchAll(PARTS)].map(([, part]) => path.join(path.dirname(file), part));
  return [file, ...parts.flatMap((part) => indexes(part))];
}

/** homes: for each name of the index, the file that holds it and its name there. */
function homes(files = indexes()) {
  const found = new Map();
  for (const index of files) {
    for (const [, list, file] of fs.readFileSync(index, "utf8").matchAll(EXPORTS)) {
      for (const { there, here } of names(list)) found.set(here, { file: path.join(path.dirname(index), file), name: there });
    }
  }
  return found;
}

/** Where the file's own imports of the package begin. A line of a text or a comment is none of them. */
function importStarts(code, filename) {
  const plugins = filename.endsWith(".tsx") ? ["typescript", "jsx"] : ["typescript"];
  const { program } = parseSync(code, { filename, babelrc: false, configFile: false, parserOpts: { plugins } });
  return new Set(program.body.filter((s) => s.type === "ImportDeclaration" && s.source.value === PACKAGE).map((s) => s.start));
}

/** direct: the code of one file with its imports pointed at the files that hold the names. */
function direct(code, filename, known) {
  let starts;
  return code.replace(IMPORTS, (whole, list, at) => {
    starts ??= importStarts(code, filename);
    if (!starts.has(at)) return whole;
    const byFile = new Map();
    for (const { there, here } of names(list)) {
      const home = known.get(there);
      if (!home) return whole;
      byFile.set(home.file, [...(byFile.get(home.file) ?? []), home.name === here ? here : `${home.name} as ${here}`]);
    }
    const lines = [...byFile].map(([file, wanted]) => {
      const to = path.relative(path.dirname(filename), file).split(path.sep).join("/");
      return `import { ${wanted.join(", ")} } from "${to.startsWith(".") ? to : `./${to}`}";`;
    });
    return lines.join(" ") + "\n".repeat(whole.split("\n").length - 1);
  });
}

/** The files of every step of the build: this folder without its tests, and the small files that take the place of others. */
const steps = () =>
  [__dirname, path.join(__dirname, "empty")].flatMap((dir) =>
    fs
      .readdirSync(dir)
      .filter((f) => f.endsWith(".js") && !f.endsWith(".test.js"))
      .sort()
      .map((f) => path.join(dir, f)),
  );

/**
 * directImports adds the step to a Metro config. Metro keeps what it made of each file: a changed index or step makes all of
 * it new. This has to be in cacheVersion: Expo's command line never asks our worker.js for its getCacheKey.
 */
function directImports(config) {
  const made = createHash("sha256");
  for (const file of [...steps(), ...indexes()]) made.update(fs.readFileSync(file));
  return {
    ...config,
    transformerPath: path.join(__dirname, "worker.js"),
    cacheVersion: `${config.cacheVersion}:${made.digest("hex")}`,
  };
}

module.exports = { PACKAGE, direct, directImports, homes, steps };
