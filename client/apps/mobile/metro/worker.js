// Expo's own step that makes each file ready for the app, with the imports pointed at their files first (directImports.js)
// without Expo's web streams (leaveOut.js), and without React Native asking for every native view (lazyNativeViews.js).
const { createHash } = require("node:crypto");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { PACKAGE, direct, homes } = require("./directImports.js");
const { lazyNativeViews } = require("./lazyNativeViews.js");
const { withoutStreams } = require("./leaveOut.js");

const expo = path.dirname(require.resolve("expo/package.json"));
const worker = require(require.resolve("@expo/metro-config/build/transform-worker/transform-worker.js", { paths: [expo] }));

/** What this step reads besides the file it is given: Metro keeps finished files, and has to make them again when these change. */
const RULES = ["directImports.js", "lazyNativeViews.js", "leaveOut.js", "empty/streams.js"].map((f) => path.join(__dirname, f));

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
    const data = lazyNativeViews(full, withoutStreams(full, original));
    if (!/\.tsx?$/.test(filename) || filename.includes("node_modules") || !data.includes(`"${PACKAGE}"`)) {
      return worker.transform(config, projectRoot, filename, data, options);
    }
    known ??= homes();
    const code = direct(data.toString("utf8"), full, known);
    return worker.transform(config, projectRoot, filename, Buffer.from(code), options);
  },
};
