// Library code the app never runs, left out of its one file of code. A library reaches these files itself, so no import
// of ours can avoid them: the bundler puts a small file in their place, which throws and says so when something calls it.
// leaveOut.test.js holds every rule to the libraries installed now.
const { readFileSync } = require("node:fs");
const path = require("node:path");

/** Each rule: the file left out, the only file that may ask for it, and what takes its place. */
const LEFT_OUT = [
  // -- Drawing --
  // Reads transform="rotate(45)" and style transforms. Our icons are fixed shapes without one (src/ui/svgShapes.ts).
  {
    file: "react-native-svg/src/lib/extract/transform.js",
    from: "react-native-svg/src/lib/extract/extractTransform.ts",
    instead: "svgTransform.js",
  },
  {
    file: "react-native-svg/src/lib/extract/transformToRn.js",
    from: "react-native-svg/src/lib/extract/extractTransform.ts",
    instead: "svgTransform.js",
  },

  // Every shape gets a set of functions for being pressed. Our icons never are: the buttons around them are.
  {
    file: "react-native-svg/src/lib/SvgTouchableMixin.ts",
    from: "react-native-svg/src/elements/Shape.tsx",
    instead: "svgTouch.js",
  },
  // Lists with headings between their rows. Ours are FlatLists. The list library offers both behind getters.
  {
    file: "@react-native/virtualized-lists/Lists/VirtualizedSectionList.js",
    from: "@react-native/virtualized-lists/index.js",
    instead: "sectionList.js",
  },

  // -- What the engine has itself --
  // For engines without promises or generators. Hermes has both, and React Native asks the engine before it loads these.
  {
    file: "react-native/Libraries/Promise.js",
    from: "react-native/Libraries/Core/polyfillPromise.js",
    instead: "engineHasIt.js",
  },
  {
    file: "regenerator-runtime/runtime.js",
    from: "react-native/Libraries/Core/setUpRegeneratorRuntime.js",
    instead: "engineHasIt.js",
  },

  // -- What another part of the app does --
  // React Native's URL loads when somebody first asks for one. Expo has put its own in that place before the app starts.
  {
    file: "react-native/Libraries/Blob/URL.js",
    from: "react-native/Libraries/Core/setUpXHR.js",
    instead: "expoHasIt.js",
  },
  // For systems without AbortController. React Native has one, and this library looks before it adds its own.
  {
    file: "abort-controller/polyfill.mjs",
    from: "expo-notifications/build/DevicePushTokenAutoRegistration.fx.js",
    instead: "abortController.js",
  },
  // The browser's observers of views. React Native offers them only when a setting of the native app is on, which is off,
  // and neither the app nor a library in it asks for one. (The pages in our WebViews have the browser's own.)
  ...["IntersectionObserver", "MutationObserver", "ResizeObserver"].map((name) => ({
    file: `react-native/src/private/setup/setUp${name}.js`,
    from: "react-native/src/private/setup/setUpDefaultReactNativeEnvironment.js",
    instead: "observers.js",
  })),
];

/**
 * Expo's web streams. Expo adds them to every app by itself, so no file asks for them: metro/worker.js puts the small file
 * in their place. The app reads whole answers only (text, json, blob, arrayBuffer), for which Expo's fetch makes a stream
 * and locks it. usedBy: the files that name streams, each looked at. A build with any other one stops.
 */
const STREAMS = {
  file: "expo/virtual/streams.js",
  instead: "streams.js",
  usedBy: [
    "expo/build/winter/runtime.native.js", // offers the next one, made only when somebody asks
    "expo/build/winter/TextDecoderStream.js",
    "expo/build/winter/fetch/FetchResponse.js",
    "expo/build/winter/fetch/RequestUtils.js", // asks whether what is sent is a stream
    "expo-file-system/build/File.js", // readableStream, writableStream and stream, which the app never calls
  ],
};

/**
 * What only works with real streams, also where the word doesn't appear: a copy of an answer, a file as a stream. It reads
 * words, not types: a copy of anything else with clone() stops the build too. Text in quotes counts, comments don't.
 */
const STREAM_USE =
  /\b(?:Readable|Writable|Transform|TextDecoder|TextEncoder|Compression|Decompression)Stream\w*|\b\w+QueuingStrategy\b|\.(?:getReader|getWriter|pipeTo|pipeThrough|tee|stream|readableStream|writableStream)\(|\.clone\(\)|\b(?:res|resp|response|answer)\??\.body\b/g;

/** isFile: whether a full path, also one of Windows, is this file of a package, wherever the package is installed. */
const isFile = (full, file) => full.replaceAll("\\", "/").endsWith(`/node_modules/${file}`);

/** The path and the code of the small file for Expo's streams. */
const SMALL = path.join(__dirname, "empty", STREAMS.instead);
const small = () => readFileSync(SMALL);

/** leaveOut adds the rules to a Metro config. What the config resolves some other way keeps working. */
function leaveOut(config) {
  const before = config.resolver.resolveRequest;
  // The source map names the small file too, or an error in it would point past the end of Expo's. Set in place, as Expo
  // does: its serializer keeps reading this same object.
  const write = config.serializer?.customSerializer;
  if (write) {
    config.serializer.customSerializer = (entry, first, ...rest) =>
      write(
        entry,
        first.map((m) => (isFile(m.path, STREAMS.file) ? { ...m, path: SMALL, getSource: small } : m)),
        ...rest,
      );
  }
  return {
    ...config,
    resolver: {
      ...config.resolver,
      // Metro's own empty file comes from a package that is published without its licence.
      emptyModulePath: path.join(__dirname, "empty/nothing.js"),
      resolveRequest(context, name, platform) {
        const found = (before ?? context.resolveRequest)(context, name, platform);
        if (found.type !== "sourceFile") return found;
        const rule = LEFT_OUT.find((r) => isFile(found.filePath, r.file) && isFile(context.originModulePath, r.from));
        return rule ? { type: "sourceFile", filePath: path.join(__dirname, "empty", rule.instead) } : found;
      },
    },
  };
}

/** What Babel has to know to read a file. */
const parserPlugins = (file) => (/\.[cm]?ts$/.test(file) ? ["typescript"] : /\.tsx$/.test(file) ? ["typescript", "jsx"] : ["flow", "jsx"]);

/** withoutComments gives the code without its comments, or all of it when it can't be read. */
function withoutComments(file, code) {
  const from = (name, by) => require.resolve(name, { paths: [path.dirname(by)] });
  const { parseSync } = require(from("@babel/core", from("@expo/metro-config/package.json", require.resolve("expo/package.json"))));
  try {
    const { comments } = parseSync(code, {
      configFile: false,
      babelrc: false,
      sourceType: "unambiguous",
      parserOpts: { plugins: parserPlugins(file) },
    });
    return comments.reduceRight((left, { start, end }) => `${left.slice(0, start)} ${left.slice(end)}`, code);
  } catch {
    return code;
  }
}

/** withoutStreams gives the code to build for a file: the small file for Expo's streams, an error for a new use of them. */
function withoutStreams(file, code) {
  if (isFile(file, STREAMS.file)) return small();
  if (!/\.[cm]?[jt]sx?$/.test(file) || STREAMS.usedBy.some((f) => isFile(file, f))) return code;
  const text = code.toString("utf8");
  if (text.search(STREAM_USE) < 0) return code;
  const [use] = withoutComments(file, text).match(STREAM_USE) ?? [];
  if (!use) return code;
  throw new Error(
    `${file} has "${use}", but this app leaves out Expo's web streams. Read whole answers, or see STREAMS in metro/leaveOut.js.`,
  );
}

module.exports = { LEFT_OUT, STREAMS, STREAM_USE, isFile, leaveOut, parserPlugins, withoutComments, withoutStreams };
