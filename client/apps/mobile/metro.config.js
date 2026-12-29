// How the app's code is put together: Expo's settings, without the library code the app never runs (metro/leaveOut.js).
// A phone app has one file of code, so nothing here can be loaded later.
const { getDefaultConfig } = require("expo/metro-config");
const { directImports } = require("./metro/directImports.js");
const { fixedExports } = require("./metro/fixedExports.js");
const { leaveNamesOut } = require("./metro/functionNames.js");
const { leaveOut } = require("./metro/leaveOut.js");
const { licences } = require("./metro/licences.js");
const { shortModules } = require("./metro/shortModules.js");
const { unusedNames } = require("./metro/unusedNames.js");

// Expo scans the whole graph before writing a release, so it can drop unused exports and their imports.
process.env.EXPO_UNSTABLE_METRO_OPTIMIZE_GRAPH = "1";
process.env.EXPO_UNSTABLE_TREE_SHAKING = "1";

module.exports = leaveNamesOut(directImports(leaveOut(licences(unusedNames(fixedExports(shortModules(getDefaultConfig(__dirname))))))));
