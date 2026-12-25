// How the app's code is put together: Expo's settings, without the library code the app never runs (metro/leaveOut.js).
// A phone app has one file of code, so nothing here can be loaded later.
const { getDefaultConfig } = require("expo/metro-config");
const { leaveOut } = require("./metro/leaveOut.js");

module.exports = leaveOut(getDefaultConfig(__dirname));
