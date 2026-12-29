// const [open, setOpen] = useState(false) is about 90 bytes in the app's code: for "[…] =" Hermes writes a whole loop over
// anything that can be listed, with what to do when it fails halfway. React always gives an array here, so its two parts are read
// by their place, which means the same: const _pair0 = useState(false), open = _pair0[0], setOpen = _pair0[1].
const path = require("node:path");
const { parserPlugins } = require("./leaveOut.js");

const expo = path.dirname(require.resolve("expo/package.json"));
const metroConfig = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { parseSync, traverse } = require(require.resolve("@babel/core", { paths: [metroConfig] }));

/** What React gives as an array of its own. Other hooks may give anything that can be listed. */
const HOOKS = ["useState", "useReducer", "useTransition"];

/** Whether a call is of one of these hooks, imported from React by its name. */
function isPairHook(p) {
  const call = p.get("init");
  if (!call.isCallExpression() || !call.get("callee").isIdentifier()) return false;
  const from = p.scope.getBinding(call.node.callee.name)?.path;
  return from?.isImportSpecifier() && from.parent.source.value === "react" && HOOKS.includes(from.node.imported.name);
}

/** statePairs gives the code of one of our files with those pairs read by place, line for line. */
function statePairs(file, code) {
  if (/[\\/]node_modules[\\/]/.test(file) || !/\.[jt]sx?$/.test(file) || !HOOKS.some((h) => code.includes(h))) return code;
  const text = code.toString("utf8");
  const parserOpts = { plugins: parserPlugins(file) };
  const ast = parseSync(text, { filename: file, configFile: false, babelrc: false, sourceType: "module", parserOpts });
  const found = [];
  traverse(ast, {
    VariableDeclarator(p) {
      const { id, init } = p.node;
      const plain = id.type === "ArrayPattern" && !id.typeAnnotation && id.elements.every((e) => !e || e.type === "Identifier");
      if (plain && isPairHook(p)) found.push({ id, end: init.end });
    },
  });
  if (found.length === 0) return code;
  let name = "_pair";
  while (text.includes(name)) name = `_${name}`;
  const changes = found.flatMap(({ id, end }, i) => {
    const own = `${name}${i}`;
    const parts = id.elements.map((e, at) => (e ? `, ${e.name} = ${own}[${at}]` : ""));
    const lines = "\n".repeat(text.slice(id.start, id.end).split("\n").length - 1);
    return [
      { start: id.start, end: id.end, put: own + lines },
      { start: end, end, put: parts.join("") },
    ];
  });
  let made = text;
  for (const { start, end, put } of changes.sort((a, b) => b.start - a.start)) made = made.slice(0, start) + put + made.slice(end);
  return Buffer.from(made);
}

module.exports = { statePairs };
