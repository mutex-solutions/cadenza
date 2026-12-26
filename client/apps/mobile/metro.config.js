// How the app's code is put together: Expo's settings, without the library code the app never runs (metro/leaveOut.js).
// A phone app has one file of code, so nothing here can be loaded later.
const { getDefaultConfig } = require("expo/metro-config");
const { directImports } = require("./metro/directImports.js");
const { leaveNamesOut } = require("./metro/functionNames.js");
const { leaveOut } = require("./metro/leaveOut.js");
const { licences } = require("./metro/licences.js");

module.exports = leaveNamesOut(directImports(leaveOut(licences(getDefaultConfig(__dirname)))));
