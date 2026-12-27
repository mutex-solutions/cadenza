// React Native knows the native side's description of each kind of view, but asks for one only when it is needed: each is a
// getter. Its UIManager then copies them all with "...", which runs every getter while the app starts, before anything is on
// screen. Here the copy becomes a link to the same object: what is asked for is there, and only that is fetched.
const { isFile } = require("./leaveOut.js");

const FILE = "react-native/Libraries/ReactNative/UIManager.js";
const COPY = "\n  ...UIManagerImpl,\n";
const LINK = "\n  __proto__: UIManagerImpl,\n";

/** lazyNativeViews gives the code to build for a file. A build stops when React Native's file no longer has the copy. */
function lazyNativeViews(file, code) {
  if (!isFile(file, FILE)) return code;
  const parts = code.toString("utf8").split(COPY);
  if (parts.length !== 2) throw new Error(`${file} changed: see metro/lazyNativeViews.js, which may no longer be needed.`);
  return Buffer.from(parts.join(LINK));
}

module.exports = { FILE, lazyNativeViews };
