// Library code the app never runs, left out of its one file of code. A library reaches these files itself, so no import
// of ours can avoid them: the bundler puts a small file in their place, which throws and says so when something calls it.
// leaveOut.test.js holds every rule to the libraries installed now.
const path = require("node:path");

/** Each rule: the file left out, the only file that may ask for it, and what takes its place. */
const LEFT_OUT = [
  // -- Drawing --
  // Reads transform="rotate(45)" and style transforms. Our icons are fixed shapes without one (src/ui/svgShapes.ts).
  {
    file: "react-native-svg/src/lib/extract/transform.js",
    from: "react-native-svg/src/lib/extract/extractTransform.ts",
    instead: "svgTransform.js",
  },
  {
    file: "react-native-svg/src/lib/extract/transformToRn.js",
    from: "react-native-svg/src/lib/extract/extractTransform.ts",
    instead: "svgTransform.js",
  },

  // -- What the engine has itself --
  // For engines without promises or generators. Hermes has both, and React Native asks the engine before it loads these.
  {
    file: "react-native/Libraries/Promise.js",
    from: "react-native/Libraries/Core/polyfillPromise.js",
    instead: "engineHasIt.js",
  },
  {
    file: "regenerator-runtime/runtime.js",
    from: "react-native/Libraries/Core/setUpRegeneratorRuntime.js",
    instead: "engineHasIt.js",
  },
];

/** isFile: whether a full path is this file of a package, wherever the package is installed. */
const isFile = (full, file) => full.split(path.sep).join("/").endsWith(`/node_modules/${file}`);

/** leaveOut adds the rules to a Metro config. What the config resolves some other way keeps working. */
function leaveOut(config) {
  const before = config.resolver.resolveRequest;
  return {
    ...config,
    resolver: {
      ...config.resolver,
      resolveRequest(context, name, platform) {
        const found = (before ?? context.resolveRequest)(context, name, platform);
        if (found.type !== "sourceFile") return found;
        const rule = LEFT_OUT.find((r) => isFile(found.filePath, r.file) && isFile(context.originModulePath, r.from));
        return rule ? { type: "sourceFile", filePath: path.join(__dirname, "empty", rule.instead) } : found;
      },
    },
  };
}

module.exports = { LEFT_OUT, leaveOut };
