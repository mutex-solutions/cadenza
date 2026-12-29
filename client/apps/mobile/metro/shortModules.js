// The code around each of the app's files, written shorter. There are about 1,470 of them, so a few bytes each are 59 KB.
// - Metro gives a file a list of the numbers of what it loads, and the file says require(_dependencyMap[2]). Here the number
//   itself stands in that place, and the list goes.
// - A file made from imports and exports marks itself with Object.defineProperty(exports, "__esModule", { value: true }).
//   A plain exports.__esModule = true does the same: who loads such a file looks at the mark and never lists its names.
//   Only Object.keys() of a whole module (import * as x) would now have the mark among them: a build with that stops
//   (wholeModules.js).
// Nothing moves: a shorter text is filled up with spaces, so the source map still fits.
const path = require("node:path");

const { isFile } = require("./leaveOut.js");
const { requireNamed } = require("./wholeModules.js");

const expo = path.dirname(require.resolve("expo/package.json"));
const metro = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { reconcileTransformSerializerPlugin } = require(path.join(metro, "build/serializer/reconcileTransformSerializerPlugin.js"));

const MARK = /^( *)Object\.defineProperty\(exports, (["'])__esModule\2, \{\s*value: true,?\s*\}\);$/gm;
const SHORT_MARK = "exports.__esModule = true;";
/** Files that keep the long mark, as code that isn't ours lists all they export: "package/build/file.js". */
const LONG_MARK = [];
const NUMBER = /\b_dependencyMap\[(\d+)\]/g;
const LIST = "_dependencyMap";

/** A text with spaces behind it, as long as the one it takes the place of. */
const filled = (short, long) => short.padEnd(long.length);

/** The short mark takes as many lines as the long one. Only the lines matter: nothing else stands beside it. */
const shortMark = (code) => code.replace(MARK, (mark, indent) => indent + SHORT_MARK + "\n".repeat(mark.split("\n").length - 1));

/**
 * shortCode gives the code of one file with the numbers in place. id: its own number, ids: the numbers of what it loads, in
 * order. A file that uses the list in another way, or loads what isn't there, keeps it. long: it keeps the long mark.
 */
function shortCode(code, id, ids, long = false) {
  const marked = long ? code : shortMark(code);
  const end = /\);?\s*$/.exec(marked);
  if (!end || ![id, ...ids].every(Number.isInteger)) return marked;
  const placed = marked.replace(NUMBER, (long, at) => (at < ids.length ? filled(String(ids[at]), long) : long));
  // The list is still named once: among what the file is given.
  if (placed.split(LIST).length !== 2) return marked;
  // Metro adds the file's number and the list before the last bracket. That one is now in a comment, behind our own end.
  return `${placed.slice(0, end.index)},${id});//)`;
}

/** The context Expo gives with each path it asks a number for. */
const contextOf = ({ platform, customTransformOptions }) => ({ platform, environment: customTransformOptions?.environment ?? "client" });

/** shortModules adds the step to a Metro config, for releases: after Expo finished each file, before it puts them together. */
function shortModules(config, longMark = LONG_MARK) {
  const write = config.serializer.customSerializer;
  config.serializer.customSerializer = async (entry, before, graph, options) => {
    if (options.dev) return write(entry, before, graph, options);
    await reconcileTransformSerializerPlugin(entry, before, graph, options);
    const context = contextOf(graph.transformOptions);
    const idOf = (file) => (file ? options.createModuleId(file, context) : null);
    const files = [];
    for (const mod of graph.dependencies.values()) {
      const output = mod.output.find((o) => o.type === "js/module");
      if (!output) continue;
      // Expo finishes a file once: it must not do it again.
      delete output.data.reconcile;
      const { code, map } = output.data;
      const marked = shortMark(code) !== code && !longMark.some((file) => isFile(mod.path, file));
      files.push({
        data: output.data,
        file: mod.path,
        code,
        map,
        marked,
        loads: [...mod.dependencies.values()].map((d) => d.absolutePath),
      });
    }
    requireNamed(files);
    for (const { data, file, code, marked, loads } of files) data.code = shortCode(code, idOf(file), loads.map(idOf), !marked);
    try {
      return await write(entry, before, graph, options);
    } finally {
      // Other steps read the files as Metro writes them.
      for (const { data, code } of files) data.code = code;
    }
  };
  return config;
}

module.exports = { shortCode, shortModules };
