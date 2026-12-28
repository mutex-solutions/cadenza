// A pattern with a class of Unicode's letters or signs, like /\p{L}/u, is a table of all their ranges in the app's code:
// up to 13 KB for one line, 45 KB together. Most are needed rarely, for a name or an address with foreign letters. Here such
// a pattern inside a function becomes one the phone makes when the function first needs it, and keeps. A pattern outside of
// functions stays as it is: making it would take time while the app starts. Of /…/.source only the text is kept.
const path = require("node:path");
const { parserPlugins } = require("./leaveOut.js");

const expo = path.dirname(require.resolve("expo/package.json"));
const metroConfig = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { parseSync, traverse } = require(require.resolve("@babel/core", { paths: [metroConfig] }));

/** latePatterns gives the code of a file with those patterns made when they are needed, line for line. */
function latePatterns(file, code) {
  if (!/\.[cm]?[jt]sx?$/.test(file) || !code.includes("\\p{")) return code;
  const text = code.toString("utf8");
  const parserOpts = { plugins: parserPlugins(file) };
  const ast = parseSync(text, { filename: file, configFile: false, babelrc: false, sourceType: "unambiguous", parserOpts });
  const found = [];
  traverse(ast, {
    RegExpLiteral(p) {
      if (!p.node.pattern.includes("\\p{")) return;
      const textOnly = p.parentPath.isMemberExpression({ computed: false }) && p.parent.property.name === "source";
      if (textOnly) found.push({ ...p.node, end: p.parent.end, textOnly });
      else if (p.getFunctionParent()) found.push(p.node);
    },
  });
  if (found.length === 0) return code;
  let name = "_late";
  while (text.includes(name)) name = `_${name}`;
  let made = text;
  for (const [i, { start, end, pattern, flags, textOnly }] of [...found.entries()].reverse()) {
    const own = `${name}${i}`;
    // A literal starts looking at the beginning each time; one that is kept has to be told.
    const again = /[gy]/.test(flags) ? `, ${own}.lastIndex = 0, ${own}` : "";
    const late = `(${own} ??= new RegExp(${JSON.stringify(pattern)}, "${flags}")${again})`;
    made = made.slice(0, start) + (textOnly ? JSON.stringify(pattern) : late) + made.slice(end);
  }
  return Buffer.from(`${made}\nvar ${found.map((_, i) => name + i).join(", ")};\n`);
}

module.exports = { latePatterns };
