// Expo's own step that makes each file ready for the app, with the imports pointed at their files first (directImports.js)
// without Expo's web streams (leaveOut.js), without React Native asking for every native view (lazyNativeViews.js), and in a
// release without the parts of React Native nobody uses (unusedNames.js), with large patterns made late (latePatterns.js), short
// scripts in our pages (pageScripts.js) and React's pairs read by their place (statePairs.js).
const { createHash } = require("node:crypto");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { PACKAGE, direct, homes } = require("./directImports.js");
const { latePatterns } = require("./latePatterns.js");
const { lazyNativeViews } = require("./lazyNativeViews.js");
const { withoutStreams } = require("./leaveOut.js");
const { pageScripts } = require("./pageScripts.js");
const { statePairs } = require("./statePairs.js");
const { withoutUnused } = require("./unusedNames.js");

const expo = path.dirname(require.resolve("expo/package.json"));
const worker = require(require.resolve("@expo/metro-config/build/transform-worker/transform-worker.js", { paths: [expo] }));

/** What this step reads besides the file it is given: Metro keeps finished files, and has to make them again when these change. */
const RULES = [
  "directImports.js",
  "latePatterns.js",
  "lazyNativeViews.js",
  "leaveOut.js",
  "pageScripts.js",
  "statePairs.js",
  "unusedNames.js",
  "empty/streams.js",
].map((f) => path.join(__dirname, f));

let known;

module.exports = {
  ...worker,
  getCacheKey(...args) {
    const hash = createHash("sha1").update(worker.getCacheKey?.(...args) ?? "");
    for (const file of RULES) hash.update(readFileSync(file));
    return hash.digest("hex");
  },
  transform(config, projectRoot, filename, original, options) {
    const full = path.resolve(projectRoot, filename);
    const ready = lazyNativeViews(full, withoutStreams(full, original));
    const data = options.dev ? ready : statePairs(full, pageScripts(full, latePatterns(full, withoutUnused(full, ready))));
    if (!/\.tsx?$/.test(filename) || filename.includes("node_modules") || !data.includes(`"${PACKAGE}"`)) {
      return worker.transform(config, projectRoot, filename, data, options);
    }
    known ??= homes();
    const code = direct(data.toString("utf8"), full, known);
    return worker.transform(config, projectRoot, filename, Buffer.from(code), options);
  },
};
