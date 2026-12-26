import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { isNative, linkedParts, officialEnv, packageHash, projectParts, withoutRandomIds, withoutVersions } from "./native-side.mjs";

let app;
beforeEach(() => {
  app = mkdtempSync(path.join(tmpdir(), "native-side-test-"));
});
afterEach(() => rmSync(app, { recursive: true, force: true }));

function put(files) {
  for (const [name, text] of Object.entries(files)) {
    mkdirSync(path.dirname(path.join(app, name)), { recursive: true });
    writeFileSync(path.join(app, name), text);
  }
}

describe("the generated native projects", () => {
  it("are the same when only Xcode's random ids differ, and not when the entries do", () => {
    const [a, b, c] = ["A1B2C3D4E5F6A1B2C3D4E5F6", "0123456789ABCDEF01234567", "FFFFFFFFFFFFFFFFFFFFFFFF"];
    const project = (x, y) => `${x} /* icon */ = {fileRef = ${y}; };\n${y} /* icon.png */;`;
    expect(withoutRandomIds(project(a, b))).toBe(withoutRandomIds(project(c, a)));
    expect(withoutRandomIds(project(a, b))).not.toBe(withoutRandomIds(project(a, a)));
  });

  it("have a part for every file, pictures and settings alike", () => {
    put({ "android/app/build.gradle": "flags", "android/res/icon.png": "x", "ios/Podfile": "y" });
    const before = projectParts(app);
    expect(Object.keys(before)).toEqual(["android/app/build.gradle", "android/res/icon.png", "ios/Podfile"]);
    put({ "android/res/icon.png": "another picture" });
    const after = projectParts(app);
    expect(Object.keys(before).filter((k) => before[k] !== after[k])).toEqual(["android/res/icon.png"]);
  });
});

describe("what is native in a package", () => {
  it.each([
    "android/src/main/java/A.kt",
    "ios/A.swift",
    "A.podspec",
    "expo-module.config.json",
    "src/NativeThing.ts",
    "src/ThingNativeComponent.ts",
  ])("%s is", (file) => expect(isNative(file)).toBe(true));
  it.each(["index.ts", "build/index.js", "README.md", "android/src/test/java/ATest.kt", "tests/a.sh", "android/build/a.class"])(
    "%s is not",
    (file) => expect(isNative(file)).toBe(false),
  );

  it("a patch that keeps the version shows, unless it changes only JavaScript", () => {
    put({ "package.json": "{}", "android/A.kt": "one", "index.js": "one" });
    const before = packageHash(app);
    put({ "index.js": "two" });
    expect(packageHash(app)).toBe(before);
    put({ "android/A.kt": "two" });
    expect(packageHash(app)).not.toBe(before);
  });
});

it("lists what is linked, once, with the platforms it is linked for", () => {
  put({
    "node_modules/expo-x/package.json": '{"name": "expo-x", "version": "1.2.3"}',
    "modules/ours/package.json": '{"name": "ours", "version": "0.1.0"}',
    "node_modules/react-native/package.json": '{"name": "react-native", "version": "0.88.1"}',
    "plugins/a.js": "",
  });
  const parts = linkedParts(app, [
    { type: "file", filePath: "plugins/a.js", reasons: ["expoConfigPlugins"] },
    { type: "contents", id: "expoAutolinkingConfig:ios", reasons: ["expoAutolinkingIos"] },
    { type: "package", filePath: "node_modules/expo-x/package.json", reasons: ["expoAutolinkingIos"] },
    { type: "dir", filePath: "modules/ours/android", reasons: ["expoAutolinkingAndroid"] },
    { type: "dir", filePath: "modules/ours/ios", reasons: ["expoAutolinkingIos"] },
    { type: "package", filePath: "node_modules/react-native/package.json", reasons: ["package:react-native"] },
  ]);
  expect(Object.entries(parts).map(([name, v]) => `${name} ${v.replace(/ ?[0-9a-f]{64}$/, "")}`)).toEqual([
    "package expo-x 1.2.3 ios",
    "package ours 0.1.0 android ios",
    "package react-native 0.88.1",
  ]);
});

it("looks at the official app, whatever is set where it runs", () => {
  const env = officialEnv({ PATH: "/bin", CADENZA_APP_VARIANT: "dev", CADENZA_UPDATES: "off", EAS_BUILD: "true" }, "/tmp/g.json");
  expect(env).toMatchObject({ PATH: "/bin", CADENZA_GOOGLE_SERVICES_FILE: "/tmp/g.json" });
  expect(Object.keys(env)).not.toEqual(expect.arrayContaining(["CADENZA_APP_VARIANT"]));
  expect(env).not.toHaveProperty("CADENZA_UPDATES");
  expect(env).not.toHaveProperty("EAS_BUILD");
});

it("takes a release's own versions for no difference, and any other setting for one", () => {
  const app = (version, runtimeVersion, scheme) => withoutVersions(JSON.stringify({ expo: { version, runtimeVersion, scheme } }));
  expect(app("0.3.4", "0.3.3", "cadenza")).toBe(app("0.3.5", "0.3.5", "cadenza"));
  expect(app("0.3.4", "0.3.3", "cadenza")).not.toBe(app("0.3.4", "0.3.3", "other"));
});
