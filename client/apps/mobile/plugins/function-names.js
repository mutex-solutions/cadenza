// Expo config plugin: Gradle compiles the app's code without the names of its functions (metro/functionNames.js says why).
const { withAppBuildGradle } = require("expo/config-plugins");
const { FLAG } = require("../metro/functionNames.js");

/** setHermesFlags adds the flag to the ones React Native's Gradle plugin uses by itself. */
function setHermesFlags(gradle) {
  if (gradle.includes(FLAG)) return gradle;
  const defaults = /^( *)\/\/ hermesFlags = \["-O", "-output-source-map"\]$/m;
  if (!defaults.test(gradle)) throw new Error("app/build.gradle no longer names Hermes's default flags: look at what they are now");
  return gradle.replace(defaults, `$1hermesFlags = ["-O", "-output-source-map", "${FLAG}"]`);
}

module.exports = (config) =>
  withAppBuildGradle(config, (c) => {
    c.modResults.contents = setHermesFlags(c.modResults.contents);
    return c;
  });
module.exports.setHermesFlags = setHermesFlags;
