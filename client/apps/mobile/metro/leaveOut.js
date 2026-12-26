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

/** What only works with real streams, also where the word doesn't appear: a copy of an answer, a file as a stream. */
const STREAM_USE =
  /\b(?:Readable|Writable|Transform|TextDecoder|TextEncoder|Compression|Decompression)Stream\w*|\b\w+QueuingStrategy\b|\.(?:getReader|getWriter|pipeTo|pipeThrough|tee|stream|readableStream|writableStream)\(|\.clone\(\)|\b(?:res|resp|response|answer)\??\.body\b/g;

/** isFile: whether a full path is this file of a package, wherever the package is installed. */
const isFile = (full, file) => full.split(path.sep).join("/").endsWith(`/node_modules/${file}`);

/** leaveOut adds the rules to a Metro config. What the config resolves some other way keeps working. */
function leaveOut(config) {
  const before = config.resolver.resolveRequest;
  return {
    ...config,
    resolver: {
      ...config.resolver,
      resolveRequest(context, name, platform) {
        const found = (before ?? context.resolveRequest)(context, name, platform);
        if (found.type !== "sourceFile") return found;
        const rule = LEFT_OUT.find((r) => isFile(found.filePath, r.file) && isFile(context.originModulePath, r.from));
        return rule ? { type: "sourceFile", filePath: path.join(__dirname, "empty", rule.instead) } : found;
      },
    },
  };
}

/** withoutStreams gives the code to build for a file: the small file for Expo's streams, an error for a new use of them. */
function withoutStreams(file, code) {
  if (isFile(file, STREAMS.file)) return readFileSync(path.join(__dirname, "empty", STREAMS.instead));
  if (!/\.[cm]?[jt]sx?$/.test(file) || STREAMS.usedBy.some((f) => isFile(file, f))) return code;
  const [use] = code.toString("utf8").match(STREAM_USE) ?? [];
  if (!use) return code;
  throw new Error(
    `${file} has "${use}", but this app leaves out Expo's web streams. Read whole answers, or see STREAMS in metro/leaveOut.js.`,
  );
}

module.exports = { LEFT_OUT, STREAMS, STREAM_USE, leaveOut, withoutStreams };
