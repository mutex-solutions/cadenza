import { existsSync, readdirSync, readFileSync, realpathSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { isFile, LEFT_OUT, leaveOut, STREAMS, STREAM_USE, withoutComments, withoutStreams } from "./leaveOut.js";

const app = path.join(import.meta.dirname, "..");
const load = createRequire(path.join(app, "package.json"));
/** The full path of a package's file as installed here, also when the package doesn't offer it by name. */
const installed = (file) => {
  const [, name = "", inside = ""] = /^((?:@[^/]+\/)?[^/]+)\/(.+)$/.exec(file) ?? [];
  const near = [app, realpathSync(path.join(app, "node_modules/react-native"))];
  const root = near.map((from) => path.join(from, from === app ? "node_modules" : "..", name)).find(existsSync) ?? "";
  return path.join(realpathSync(root), inside);
};
const elsewhere = path.join(app, "src/ui/Icon.tsx");
const resolve = leaveOut({ resolver: {} }).resolver.resolveRequest;
const ask = (from, filePath) => {
  const context = { originModulePath: from, resolveRequest: () => ({ type: "sourceFile", filePath }) };
  return resolve(context, "any", "android").filePath;
};

describe("code left out of the phone app", () => {
  it.each(LEFT_OUT)("$file is still asked for by $from, and is left out", (rule) => {
    const [file, from] = [installed(rule.file), installed(rule.from)];
    expect(existsSync(file), "the library moved it: change or remove the rule").toBe(true);
    const name = path.basename(rule.file, ".js");
    expect(readFileSync(from, "utf8")).toMatch(new RegExp(`(from |require\\()['"][^'"]*\\b${name}['"]`));
    expect(ask(from, file)).toBe(path.join(app, "metro/empty", rule.instead));
  });

  it.each(LEFT_OUT)("$file stays for anyone else who asks", (rule) => {
    expect(ask(elsewhere, installed(rule.file))).toBe(installed(rule.file));
  });

  it("leaves every other file as it was found", () => {
    const from = installed("react-native-svg/src/lib/extract/extractTransform.ts");
    expect(ask(from, elsewhere)).toBe(elsewhere);
  });

  // -- Drawing --

  it("says so when the app draws an svg with a transform text after all", () => {
    const { parse } = load("./metro/empty/svgTransform.js");
    expect(() => parse("rotate(45)")).toThrow(/leaves out react-native-svg's transform text/);
  });

  // -- What the engine has itself --

  // React Native's own check decides: with an engine like Hermes it never loads what is left out, on any other it fails at once.
  it.each([
    ["Promise", "react-native/Libraries/Core/polyfillPromise.js"],
    ["generators", "react-native/Libraries/Core/setUpRegeneratorRuntime.js"],
  ])("%s come from the engine: React Native loads its own only when a check of the engine fails", (_what, file) => {
    const code = readFileSync(installed(file), "utf8");
    expect(code).toMatch(/HermesInternal\?\.hasPromise|if \(!hasNativeGenerator\)/);
    expect(() => load("./metro/empty/engineHasIt.js")).toThrow(/needs an engine that has them/);
  });
});

// -- Expo's web streams --

/** Every file of code under a folder, without tests and without what only runs on a computer. */
const codeIn = (dir) =>
  readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name);
    if (e.isDirectory()) return /^(node_modules|__tests__|__mocks__|test|scripts|cli|plugin|android|ios)$/.test(e.name) ? [] : codeIn(full);
    return /\.[cm]?[jt]sx?$/.test(e.name) && !/\.(test|d)\.[cm]?[jt]sx?$/.test(e.name) ? [full] : [];
  });
/** Whether the app may get this file: Expo's libraries carry their source in src beside the build the app gets. */
const carried = (file) => !/[\\/]node_modules[\\/]expo[^\\/]*[\\/]src[\\/]/.test(file) && !isFile(file, STREAMS.file);
/** Each use of streams in a file's code, and what it does with a reader or a stream's controller. */
const STEP = new RegExp(`${STREAM_USE.source}|\\.(?:read|cancel|releaseLock|enqueue|close)\\(|\\.(?:closed|locked|desiredSize)\\b`, "g");
const steps = (file, code) => [...withoutComments(file, code).matchAll(STEP)].map(([use]) => use);
const refused = (file) => {
  try {
    withoutStreams(file, readFileSync(file));
    return false;
  } catch {
    return true;
  }
};

describe("Expo's web streams, left out of the phone app", () => {
  const expo = path.dirname(load.resolve("expo/package.json"));

  it("are still added by Expo to every app, and the small file takes their place", () => {
    const cli = createRequire(path.join(expo, "package.json")).resolve("@expo/cli/package.json");
    const adds = readFileSync(path.join(path.dirname(cli), "build/src/start/server/metro/withMetroMultiPlatform.js"), "utf8");
    expect(adds).toContain(`require.resolve('${STREAMS.file}')`);
    const built = withoutStreams(installed(STREAMS.file), readFileSync(installed(STREAMS.file))).toString();
    expect(built).toBe(readFileSync(path.join(app, "metro/empty", STREAMS.instead), "utf8"));
  });

  it("are used by nothing else in the app, its packages and its libraries", () => {
    const { dependencies } = load("./package.json");
    const libraries = [...Object.keys(dependencies), "expo-modules-core", "whatwg-fetch"].map((name) => {
      const from = [app, expo, realpathSync(path.join(app, "node_modules/react-native"))];
      const at = from.map((f) => path.join(f, f === app ? "node_modules" : "..", name)).find(existsSync);
      expect(at, name).toBeDefined();
      return realpathSync(at);
    });
    const files = [path.join(app, "src"), path.join(app, "modules"), ...libraries].flatMap(codeIn).filter(carried);
    expect(files.length).toBeGreaterThan(1500);
    expect(files.filter(refused)).toEqual([]);
  });

  // A new line here is a new use: see that the small file can do it before you add it.
  it("are used by Expo only in the ways that were looked at", () => {
    const uses = STREAMS.usedBy.map((file) => {
      return [file.split("/").at(-1), steps(file, readFileSync(installed(file), "utf8"))];
    });
    expect(Object.fromEntries(uses)).toMatchInlineSnapshot(`
      {
        "FetchResponse.js": [
          ".getReader(",
          "ReadableStream",
          ".read(",
          ".close(",
          ".releaseLock(",
          ".enqueue(",
          ".releaseLock(",
          ".cancel(",
          ".getReader(",
          ".read(",
          ".releaseLock(",
          ".desiredSize",
          ".close(",
          ".desiredSize",
          ".enqueue(",
          "ReadableStream",
          ".tee(",
          ".getReader(",
          ".locked",
        ],
        "File.js": [
          "ReadableStream",
          "WritableStream",
          ".readableStream(",
        ],
        "RequestUtils.js": [
          ".getReader(",
          ".read(",
          "ReadableStream",
        ],
        "TextDecoderStream.js": [
          "TextDecoderStream",
          "TransformStream",
          ".enqueue(",
          ".enqueue(",
          "TextEncoderStream",
          "TransformStream",
          ".enqueue(",
          ".enqueue(",
        ],
        "runtime.native.js": [
          "TextDecoderStream",
          "TextDecoderStream",
          "TextDecoderStream",
          "TextEncoderStream",
          "TextDecoderStream",
          "TextEncoderStream",
        ],
      }
    `);
  });

  it("show a new step with a reader too, not only a new reader", () => {
    const [lock, unlock] = ["this.body?.getReader();", "this.body?.getReader().releaseLock();"];
    expect(steps("a.js", lock)).toEqual([".getReader("]);
    expect(steps("a.js", unlock)).toEqual([".getReader(", ".releaseLock("]);
  });

  it.each(["/", "\\"])("are found by the same rules in paths written with %s", (slash) => {
    const at = (file) => ["C:", "app", "node_modules", ...file.split("/")].join(slash);
    expect(withoutStreams(at(STREAMS.file), Buffer.from("")).toString()).toContain("leaves out Expo's web streams");
    const code = Buffer.from("new ReadableStream()");
    expect(withoutStreams(at("expo/build/winter/fetch/FetchResponse.js"), code)).toBe(code);
    expect(() => withoutStreams(at("other/index.js"), code)).toThrow(/leaves out Expo's web streams/);
    expect(["expo/src/winter/fetch/FetchResponse.ts", STREAMS.file, "expo/build/index.js"].map((f) => carried(at(f)))).toEqual([
      false,
      false,
      true,
    ]);
  });

  it.each([
    "for await (const part of res.body) add(part);",
    "const again = answer.clone();",
    "const reader = (await got).body.getReader();",
    "new CompressionStream('gzip')",
    "send(file.stream())",
    "const all = `${res.body}`; // https://a.test",
    'const Streams = globalThis["ReadableStream"];',
    // A copy of anything counts: the build can't tell what is copied.
    "const later = date.clone();",
  ])("stop the build when a file asks for them: %s", (line) => {
    expect(() => withoutStreams(path.join(app, "src/new.ts"), Buffer.from(line))).toThrow(/new\.ts has ".+", but this app leaves out/);
  });

  it("stop the build in the step Metro runs, and what Metro kept from before this rule is made again", () => {
    const worker = load("./metro/worker.js");
    expect(() => worker.transform({}, app, "src/new.ts", Buffer.from("res.body"), {})).toThrow(/leaves out Expo's web streams/);
    const own = createRequire(path.join(expo, "package.json"))("@expo/metro-config/build/transform-worker/transform-worker.js");
    const { transformer } = load("./metro.config.js");
    expect(worker.getCacheKey(transformer, { projectRoot: app })).not.toBe(own.getCacheKey(transformer, { projectRoot: app }));
  });

  const rules = ["directImports.js", "lazyNativeViews.js", "leaveOut.js", "empty/streams.js"];
  it.each(rules)("make Metro build everything again when %s changes", (rule) => {
    const fs = load("node:fs");
    const [read, id] = [fs.readFileSync, load.resolve("./metro/worker.js")];
    const { transformer } = load("./metro.config.js");
    let added = "";
    // As text when it is asked for as text: Node reads a rule with it that no test before has loaded.
    fs.readFileSync = (file, ...rest) => {
      const now = read(file, ...rest);
      if (file !== path.join(app, "metro", rule)) return now;
      return typeof now === "string" ? now + added : Buffer.concat([now, Buffer.from(added)]);
    };
    const kept = load.cache[id];
    delete load.cache[id];
    try {
      const { getCacheKey } = load(id);
      const key = () => getCacheKey(transformer, { projectRoot: app });
      const before = key();
      expect(key()).toBe(before);
      added = " ";
      expect(key()).not.toBe(before);
    } finally {
      fs.readFileSync = read;
      load.cache[id] = kept;
    }
  });

  it("are named in the source map as the small file, so an error's lines point at real ones", async () => {
    const seen = [];
    const customSerializer = async (...args) => void seen.push(args);
    const { serializer } = leaveOut({ resolver: {}, serializer: { customSerializer } });
    const [streams, other] = [installed(STREAMS.file), elsewhere].map((file) => ({
      path: file,
      output: [file],
      getSource: () => readFileSync(file),
    }));
    await serializer.customSerializer("index.ts", [other, streams], "graph", "options");
    const [entry, [first, small], graph, options] = seen[0];
    expect([entry, first, graph, options]).toEqual(["index.ts", other, "graph", "options"]);
    const instead = path.join(app, "metro/empty", STREAMS.instead);
    expect([small.path, small.output]).toEqual([instead, streams.output]);
    expect(small.getSource().toString()).toBe(readFileSync(instead, "utf8"));
  });

  it("leave whole answers and other files alone", () => {
    const code = Buffer.from("const words = await res.text(); post.body.trim();");
    expect(withoutStreams(path.join(app, "src/new.ts"), code)).toBe(code);
    for (const said of ["// res.body is not used here", "/* never res.clone() */ const a = 1;", "const b = <p>{/* res.body */}</p>;"]) {
      expect(withoutStreams(path.join(app, "src/new.tsx"), Buffer.from(said)).toString()).toBe(said);
    }
    const picture = Buffer.from("res.body");
    expect(withoutStreams(path.join(app, "assets/icon.png"), picture)).toBe(picture);
  });

  it("say what is missing when something asks for more than a lock", async () => {
    const names = ["ReadableStream", "WritableStream", "TransformStream"];
    const before = names.map((name) => Object.getOwnPropertyDescriptor(globalThis, name));
    try {
      new Function(readFileSync(path.join(app, "metro/empty", STREAMS.instead), "utf8"))();
      const says = /leaves out Expo's web streams/;
      const stream = new ReadableStream({});
      expect(() => stream.tee()).toThrow(says);
      expect(() => stream.pipeThrough({})).toThrow(says);
      await expect(stream.cancel()).rejects.toThrow(says);
      await expect(stream.getReader().read()).rejects.toThrow(says);
      const { body } = { body: new ReadableStream({}) };
      await expect((async () => await body.getReader().closed)()).rejects.toThrow(says);
      const pieces = async () => {
        for await (const part of body) void part;
      };
      await expect(pieces()).rejects.toThrow(says);
      expect(() => body.values()).toThrow(says);
      expect(() => ReadableStream.from([])).toThrow(says);
      expect(() => new ReadableStream({ type: "bytes" })).toThrow(says);
      expect(() => new WritableStream()).toThrow(says);
      expect(() => new (class extends TransformStream {})()).toThrow(says);
    } finally {
      names.forEach((name, i) => Object.defineProperty(globalThis, name, before[i]));
    }
  });
});
