// React Native's index offers everything it has, each part behind a getter, so the app's one file of code would carry every
// part: buttons of other looks, drawers, switches. No tool sees that nobody asks for them. Here the index loses the names
// that nothing in the app uses. A release build then reads what is in the app, and stops when something uses one after all.
const { isFile } = require("./leaveOut.js");

const FILE = "react-native/index.js";

/** Names of React Native that nothing in the app uses, on Android and on iPhone. To use one, take it off this list. */
const UNUSED = [
  // Views the app draws itself (src/ui) or doesn't have.
  ...["Button", "DrawerLayoutAndroid", "ImageBackground", "InputAccessoryView", "ProgressBarAndroid", "SafeAreaView", "SectionList"],
  ...["Switch", "TouchableHighlight", "TouchableNativeFeedback", "TouchableOpacity", "TouchableWithoutFeedback"],
  ...["VirtualizedSectionList", "experimental_LayoutConformance", "unstable_VirtualView", "unstable_VirtualArray"],
  ...["unstable_createVirtualCollectionView", "unstable_VirtualColumn", "unstable_VirtualColumnGenerator", "unstable_VirtualRow"],
  ...["unstable_getScrollParent", "unstable_DEFAULT_INITIAL_NUM_TO_RENDER", "VirtualViewMode"],
  // Parts of the phone the app reaches through Expo or its own modules, or not at all.
  ...["ActionSheetIOS", "Clipboard", "PermissionsAndroid", "PushNotificationIOS", "Share", "ToastAndroid", "Vibration"],
  // Helpers.
  ...["codegenNativeCommands", "codegenNativeComponent", "requireNativeComponent", "ReactNativeVersion", "Systrace"],
  ...["DevMenu", "DevSettings", "LogBox", "DeviceInfo", "DynamicColorIOS", "PlatformColor", "LayoutAnimation"],
  ...["useAnimatedColor", "useAnimatedValue", "useAnimatedValueXY", "UTFSequence"],
];

const getter = (name) => new RegExp(`^  get ${name}\\(\\) \\{\\n(?:    .*\\n)+?  \\},\\n`, "m");

/** withoutUnused gives the code to build for a file: React Native's index without those names, line for line. */
function withoutUnused(file, code) {
  if (!isFile(file, FILE)) return code;
  let text = code.toString("utf8");
  for (const name of UNUSED) {
    if (!getter(name).test(text)) throw new Error(`${file} has no ${name} any more: take it off the list in metro/unusedNames.js.`);
    text = text.replace(getter(name), (lines) => lines.replace(/[^\n]/g, ""));
  }
  return Buffer.from(text);
}

const LEFT_OUT = UNUSED.join("|");

/**
 * The names on the list that a written file uses. at: the place of React Native's index among what the file loads. The
 * build writes "var _reactNative = require(_dependencyMap[2]);" and then "_reactNative.Switch".
 */
function usesOf(code, at) {
  const held = [...code.matchAll(new RegExp(`(\\w+) = require\\(_dependencyMap\\[${at}\\]\\);`, "g"))].map(([, name]) => name);
  if (held.length === 0)
    throw new Error("metro/unusedNames.js can't tell which names of React Native are used: the build writes it another way now.");
  const use = new RegExp(`\\b(?:${held.join("|")})\\.(${LEFT_OUT})\\b`, "g");
  const taken = [...code.matchAll(new RegExp(`\\{([^{}]*)\\} = (?:${held.join("|")})\\b`, "g"))].flatMap(
    ([, list]) => list.match(/\w+/g) ?? [],
  );
  return [...new Set([...[...code.matchAll(use)].map(([, name]) => name), ...taken.filter((name) => UNUSED.includes(name))])];
}

/** Stops a release with a use of a name that is no longer there. */
function requireUnused(modules) {
  for (const mod of modules) {
    const at = [...mod.dependencies.values()].findIndex((d) => d.absolutePath && isFile(d.absolutePath, FILE));
    if (at < 0) continue;
    const used = usesOf(mod.output.map((o) => o.data.code).join("\n"), at);
    if (used.length > 0)
      throw new Error(`${mod.path} uses ${used.join(", ")} of React Native, which this app leaves out: see metro/unusedNames.js.`);
  }
}

/** unusedNames adds the check to a Metro config. The names themselves are taken out in metro/worker.js. */
function unusedNames(config) {
  const write = config.serializer.customSerializer;
  config.serializer.customSerializer = async (entry, before, graph, options) => {
    const written = await write(entry, before, graph, options);
    if (!options.dev) requireUnused(graph.dependencies.values());
    return written;
  };
  return config;
}

module.exports = { FILE, UNUSED, requireUnused, unusedNames, usesOf, withoutUnused };
