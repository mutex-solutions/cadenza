// In a release the mark of a file with exports is a plain name among its others (shortModules.js), so code that lists such a
// file whole, and not name by name, would find "__esModule" there, which it doesn't while developing. This finds that code in
// the finished files, so that the build can stop. It follows a file's exports through variables, through the functions they
// are given to in the same file, and through other files that hand them on under a name or as their default.
// It doesn't see what a function gives back later (`() => require("./screens")`): only reads by name follow there today.
const path = require("node:path");

const expo = path.dirname(require.resolve("expo/package.json"));
const metro = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { parseSync, traverse } = require(require.resolve("@babel/core", { paths: [metro] }));
const { decode } = require(require.resolve("@jridgewell/sourcemap-codec", { paths: [path.join(metro, "build/serializer")] }));

const LOADS = new Set(["require", "_$$_IMPORT_ALL"]);
/** Loads the default of a file with the mark, which is one of its names. */
const LOADS_DEFAULT = "_$$_IMPORT_DEFAULT";
/** What lists the names of what it is given, or copies them. Two are missing: they give the mark while developing too. */
const LISTS = /^(Object\.(keys|values|entries|assign|getOwnPropertyDescriptors)|JSON\.stringify|structuredClone)$/;
/** The same, as compilers write it into a file. */
const COPIES = /^_+(extends|assign|object_?spread(_?props|2)?|spread(Values|Props))\d*$/i;
/** Hands the exports of one file on as those of another, which has a mark of its own. */
const HANDS_ON = /^_+(export_?star|reExport)$/i;
/** Babel's step around a default or a whole module, as a file of its own: it gives a file with the mark back as it is. */
const SHARED_STEP = /\/@babel\/runtime\/helpers\/interopRequire(Default|Wildcard)\.js$/;
/** Code that knows the mark, or writes the names it finds into its own exports. */
const KNOWS = /__esModule|\bexports\[|\(exports,/;

/** The name of a function that is called: Object.keys, or merge for (0, _tools.merge). */
const nameOf = (node) => {
  if (node.type === "SequenceExpression") return nameOf(node.expressions.at(-1));
  if (node.type !== "MemberExpression") return node.name ?? "";
  return node.object.name && !node.computed ? `${node.object.name}.${node.property.name}` : "";
};

/** The line of the source that a place in the built code comes from. */
function sourceLine(map, { line, column }) {
  const places = typeof map?.mappings === "string" ? decode(map.mappings)[line - 1] : null;
  const at = places?.findLast((place) => place.length > 1 && place[0] <= column);
  return at ? at[2] + 1 : line;
}

/**
 * wholeUses gives the places that list a marked file whole, as { file, line, of }. files: each with its file (a path), code, map,
 * loads (the paths of what it loads, in order) and marked. The code still says require(_dependencyMap[2]).
 */
function wholeUses(files) {
  const marked = new Set(files.filter((f) => f.marked).map((f) => f.file));
  /** File → name → the file whose exports it gives there. "" is all it gives. */
  const handed = new Map();
  const asked = files.flatMap((from) => {
    const found = [];
    const ast = parseSync(from.code, { configFile: false, babelrc: false, sourceType: "script" });
    traverse(ast, {
      CallExpression(call) {
        const { callee, arguments: args } = call.node;
        const whole = LOADS.has(callee.name);
        if ((!whole && callee.name !== LOADS_DEFAULT) || args[0]?.object?.name !== "_dependencyMap") return;
        found.push({ from, call, of: from.loads[args[0].property.value], whole });
      },
    });
    return found;
  });

  const uses = new Map();
  let seen;
  let more = true;

  function hand(from, name, of) {
    const names = handed.get(from.file) ?? handed.set(from.file, new Map()).get(from.file);
    if (names.has(name)) return;
    names.set(name, of);
    more = true;
  }

  function found(from, at, of) {
    if (!marked.has(of) || KNOWS.test(from.code.slice(at.getStatementParent().node.start, at.getStatementParent().node.end))) return;
    const use = { file: from.file, line: sourceLine(from.map, at.node.loc.start), of };
    uses.set(JSON.stringify(use), use);
  }

  /** What a function does with the exports it is given at one place. */
  function given(from, fn, place, of) {
    if (KNOWS.test(from.code.slice(fn.node.start, fn.node.end))) return;
    const param = fn.get("params")[place];
    if (param) named(from, param.isAssignmentPattern() ? param.get("left") : param, of);
  }

  /** What becomes of the exports under the name, or the names, they are given. */
  function named(from, target, of) {
    if (target.isIdentifier()) {
      for (const use of target.scope.getBinding(target.node.name)?.referencePaths ?? []) follow(from, use, of);
    } else if (target.isObjectPattern()) {
      for (const part of target.get("properties")) {
        if (part.isRestElement()) found(from, part, of);
        else if (handed.get(of)?.has(part.node.key.name)) named(from, part.get("value"), handed.get(of).get(part.node.key.name));
      }
    }
  }

  function called(from, value, call, of) {
    const callee = call.get("callee");
    const name = nameOf(callee.node);
    if (LISTS.test(name) || COPIES.test(name)) return found(from, call, of);
    if (HANDS_ON.test(name)) return;
    const root = callee.isSequenceExpression() ? callee.get("expressions").at(-1) : callee;
    let fn = root;
    if (root.isIdentifier()) {
      const made = root.scope.getBinding(root.node.name)?.path;
      fn = made?.isVariableDeclarator() ? made.get("init") : made;
    }
    if (fn?.isFunction()) {
      given(from, fn, value.key, of);
      // What makes a default or a whole module of another kind of file gives a marked one back as it is.
      if (KNOWS.test(from.code.slice(fn.node.start, fn.node.end))) follow(from, call, of);
      return;
    }
    // A function of another file: what it does with the names can't be seen from here.
    const owner = root.isMemberExpression() ? root.get("object") : root;
    const init = owner.isIdentifier() ? owner.scope.getBinding(owner.node.name)?.path.node.init : owner.node;
    const loaded = init?.type === "MemberExpression" ? init.object : init;
    if (loaded?.type !== "CallExpression" || !(LOADS.has(loaded.callee.name) || loaded.callee.name === LOADS_DEFAULT)) return;
    if (SHARED_STEP.test(from.loads[loaded.arguments[0]?.property?.value])) follow(from, call, of);
    else found(from, call, of);
  }

  /** What the code around a value does with it, when the value is all that the file `of` exports. */
  function follow(from, value, loaded) {
    if (seen.has(value.node)) return;
    seen.add(value.node);
    const of = handed.get(loaded)?.get("") ?? loaded;
    const { parentPath: around, key } = value;
    if (around.isMemberExpression() || around.isOptionalMemberExpression()) {
      const { computed, property } = around.node;
      const next = key === "object" && !computed && handed.get(of)?.get(property.name);
      if (next) follow(from, around, next);
    } else if (around.isVariableDeclarator()) named(from, around.get("id"), of);
    else if (around.isAssignmentExpression() && key === "right") {
      const left = around.get("left");
      const to = nameOf(left.node);
      if (to === "module.exports") hand(from, "", of);
      else if (to.startsWith("exports.")) hand(from, to.slice("exports.".length), of);
      else named(from, left, of);
      follow(from, around, of);
    } else if (around.isReturnStatement()) {
      const getter = around.getFunctionParent();
      if (getter?.isObjectMethod({ kind: "get" }) && nameOf(getter.parentPath.parent.left ?? {}) === "module.exports")
        hand(from, getter.node.key.name, of);
    } else if (around.isObjectProperty() && key === "value") {
      if (nameOf(around.parentPath.parent.left ?? {}) === "module.exports") hand(from, around.node.key.name, of);
    } else if (around.isCallExpression() && value.listKey === "arguments") called(from, value, around, of);
    else if (around.isSpreadElement() && around.parentPath.isObjectExpression()) found(from, around, of);
    else if (around.isForInStatement() && key === "right") found(from, around, of);
    else if (around.isLogicalExpression() || around.isAwaitExpression()) follow(from, around, of);
    else if (around.isConditionalExpression() && key !== "test") follow(from, around, of);
    else if (around.isSequenceExpression() && key === around.node.expressions.length - 1) follow(from, around, of);
  }

  // A name handed on is known only after its file was read, and may be handed on again.
  while (more) {
    more = false;
    seen = new Set();
    for (const { from, call, of, whole } of asked) {
      const all = whole ? of : marked.has(of) && handed.get(of)?.get("default");
      if (all) follow(from, call, all);
    }
  }
  return [...uses.values()];
}

/** Stops a build with code that lists a marked file whole. */
function requireNamed(files) {
  const uses = wholeUses(files);
  if (uses.length === 0) return;
  const lines = uses.map(
    ({ file, line, of }) =>
      `${file}:${line} lists or copies everything a file exports, and in a release "__esModule" is among it: read the names it needs one by one, or, when that code isn't ours, add ${of.split("/node_modules/").at(-1)} to LONG_MARK in metro/shortModules.js.`,
  );
  throw new Error(lines.join("\n"));
}

module.exports = { requireNamed, wholeUses };
