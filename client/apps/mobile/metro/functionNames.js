// The names of functions stay out of the app's code. Hermes keeps a second, larger header for almost every function that
// has a name (36 bytes each, about 430 KB together), and the names themselves. The app never reads them: only the lines
// of an error's stack do. Where in the code an error happened stays in each line, and the source map turns that into file and line
// (README.md, "Read an error of a released app").
// `expo export` (updates over the air, and the size measured by hand) has no setting for the compiler's flags, only for
// the folder it takes the compiler from: ours adds the flag and calls the real one. Gradle takes the flag itself
// (plugins/function-names.js). Xcode's script takes neither, so an iPhone build keeps the names and is larger.
const path = require("node:path");

const FLAG = "-fstrip-function-names";

/** leaveNamesOut points Expo at our compiler step. A folder someone chose before stays. */
function leaveNamesOut(config, env = process.env, platform = process.platform) {
  // Windows can't start a script by its name: the export there works and keeps the names.
  if (platform !== "win32") env.REACT_NATIVE_OVERRIDE_HERMES_DIR ??= path.join(__dirname, "hermes");
  return config;
}

module.exports = { FLAG, leaveNamesOut };
