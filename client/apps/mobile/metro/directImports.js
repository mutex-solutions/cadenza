// Imports from the index of @cadenza/app-state, pointed at the files that hold the names while the app is built.
// The index has a small function for each of its names, and the phone's one file of code would carry them all (about 23 KB).
// Our source keeps importing from the package. Only whole import lines change, and each keeps its number of lines, so an
// error still names the right line. An import this doesn't understand stays as it is: larger, never wrong.
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");

const PACKAGE = "@cadenza/app-state";
const src = path.join(__dirname, "../../../packages/app-state/src");

const EXPORTS = /^export \{([^{}]*)\} from "(\.\/[^"]+)";$/gm;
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

/** homes: for each name of the index, the file that holds it and its name there. */
function homes(index = fs.readFileSync(path.join(src, "index.ts"), "utf8")) {
  const found = new Map();
  for (const [, list, file] of index.matchAll(EXPORTS)) {
    for (const { there, here } of names(list)) found.set(here, { file: path.join(src, file), name: there });
  }
  return found;
}

/** direct: the code of one file with its imports pointed at the files that hold the names. */
function direct(code, filename, known) {
  return code.replace(IMPORTS, (whole, list) => {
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

/** directImports adds the step to a Metro config. Metro keeps what it made of each file: a changed index or step makes all of it new. */
function directImports(config) {
  const made = createHash("sha256");
  for (const file of [__filename, path.join(__dirname, "worker.js"), path.join(src, "index.ts")]) made.update(fs.readFileSync(file));
  return {
    ...config,
    transformerPath: path.join(__dirname, "worker.js"),
    cacheVersion: `${config.cacheVersion}:${made.digest("hex")}`,
  };
}

module.exports = { PACKAGE, direct, directImports, homes };
