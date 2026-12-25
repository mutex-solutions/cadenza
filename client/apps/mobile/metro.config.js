// How the app's code is put together: Expo's settings, without the library code the app never runs (metro/leaveOut.js).
// A phone app has one file of code, so nothing here can be loaded later.
const { getDefaultConfig } = require("expo/metro-config");
const { directImports } = require("./metro/directImports.js");
const { leaveOut } = require("./metro/leaveOut.js");

module.exports = directImports(leaveOut(getDefaultConfig(__dirname)));
