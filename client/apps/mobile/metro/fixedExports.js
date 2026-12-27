// Expo offers two ways to write modules: getters for live bindings, or plain values. The latter saves a function
// per getter, but choosing it for the whole app would break circular imports (notably File, Directory and Paths).
const path = require("node:path");
const expo = path.dirname(require.resolve("expo/package.json"));
const metro = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { traverse, types } = require(require.resolve("@babel/core", { paths: [metro] }));
const { treeShakeSerializer } = require(path.join(metro, "build/serializer/treeShakeSerializerPlugin.js"));
const { reconcileTransformSerializerPlugin } = require(path.join(metro, "build/serializer/reconcileTransformSerializerPlugin.js"));

/** Even a local let exported under another name needs a getter if it's written again. */
function changes(ast) {
  if (!ast) return false;
  let mutable = false;
  traverse(ast, {
    Program(p) {
      for (const node of p.node.body) {
        if (!types.isExportNamedDeclaration(node) || node.source) continue;
        const names = node.declaration
          ? Object.keys(types.getBindingIdentifiers(node.declaration, false, true))
          : node.specifiers.map((s) => s.local.name);
        if (names.some((name) => !p.scope.getBinding(name)?.constant)) mutable = true;
      }
      p.stop();
    },
  });
  return mutable;
}

/** Can a module be read before it finishes loading? */
function circular(start, modules) {
  const seen = new Set();
  function reachesStart(mod) {
    if (!mod || seen.has(mod)) return false;
    seen.add(mod);
    for (const { absolutePath } of mod.dependencies.values()) {
      if (absolutePath === start.path || reachesStart(modules.get(absolutePath))) return true;
    }
    return false;
  }
  return reachesStart(start);
}

/** A changing export also needs live reads all the way through any re-exports. */
function fixedModules(modules) {
  const fixed = new Map(modules);
  function keepLive(file) {
    if (!fixed.delete(file)) return;
    for (const parent of modules.get(file).inverseDependencies) keepLive(parent);
  }
  for (const mod of modules.values()) {
    if (mod.output.some((o) => changes(o.data.ast))) keepLive(mod.path);
  }
  for (const [file, mod] of fixed) {
    // React Native loads components on first use. Don't read its getters at import time.
    if ([...mod.dependencies.values()].some((d) => d.data.name === "react-native") || circular(mod, modules)) fixed.delete(file);
  }
  return fixed;
}

/** Shake once with the full graph. Finish the fixed modules first, then let Expo finish the rest and write the map. */
function fixedExports(config) {
  const write = config.serializer.customSerializer;
  config.serializer.customSerializer = async (entry, before, graph, options) => {
    const custom = graph.transformOptions.customTransformOptions;
    if (!options.serializerOptions?.usedExports || String(custom?.optimize) !== "true") return write(entry, before, graph, options);
    await treeShakeSerializer(entry, before, graph, options);
    const dependencies = fixedModules(graph.dependencies);
    const transformOptions = { ...graph.transformOptions, customTransformOptions: { ...custom, liveBindings: "false" } };
    await reconcileTransformSerializerPlugin(entry, before, { ...graph, dependencies, transformOptions }, options);
    // The normal pass skips outputs without a pending transform. Never run either step twice.
    for (const mod of dependencies.values()) for (const output of mod.output) delete output.data.reconcile;
    return write(entry, before, graph, { ...options, serializerOptions: { ...options.serializerOptions, usedExports: false } });
  };
  return config;
}

module.exports = { fixedExports, fixedModules };
