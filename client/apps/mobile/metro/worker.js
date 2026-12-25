// Expo's own step that makes each file ready for the app, with the imports pointed at their files first (directImports.js).
const path = require("node:path");
const { PACKAGE, direct, homes } = require("./directImports.js");

const expo = path.dirname(require.resolve("expo/package.json"));
const worker = require(require.resolve("@expo/metro-config/build/transform-worker/transform-worker.js", { paths: [expo] }));

let known;

module.exports = {
  ...worker,
  transform(config, projectRoot, filename, data, options) {
    if (!/\.tsx?$/.test(filename) || filename.includes("node_modules") || !data.includes(`"${PACKAGE}"`)) {
      return worker.transform(config, projectRoot, filename, data, options);
    }
    known ??= homes();
    const code = direct(data.toString("utf8"), path.resolve(projectRoot, filename), known);
    return worker.transform(config, projectRoot, filename, Buffer.from(code), options);
  },
};
