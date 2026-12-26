// What the official app's native build is made of, as JSON: a name for each part and a hash of its content. Two
// releases with the same parts take the same updates over the air. `cadenza-check patch` runs it for both and compares.
//   node scripts/native-side.mjs <copy>/client/apps/mobile
// The parts are the native projects `expo prebuild` generates (settings, pictures, fonts, certificate, what the config
// plugins change) and the native packages and modules linked into them, which @expo/fingerprint lists.
// It generates android/ and ios/ in that folder and changes its app.json, so give it a copy with its packages installed.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { basename, dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const sha = (data) => createHash("sha256").update(data).digest("hex");

/** Every file below dir as a path with "/", sorted; keep sees the path and leaves out what it returns false for. */
function files(dir, keep = () => true) {
  return readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((e) => e.isFile())
    .map((e) => relative(dir, join(e.parentPath, e.name)).split(sep).join("/"))
    .filter(keep)
    .sort();
}

/** An Xcode project names its entries with random ids: each becomes its place in the file. */
export function withoutRandomIds(project) {
  const seen = new Map();
  return project.replace(/\b[0-9A-F]{24}\b/g, (id) => {
    if (!seen.has(id)) seen.set(id, `id${seen.size}`);
    return seen.get(id);
  });
}

/** The generated projects, one part for each file. */
export function projectParts(app) {
  const parts = {};
  for (const platform of ["android", "ios"])
    for (const file of files(join(app, platform))) {
      const data = readFileSync(join(app, platform, file));
      parts[`${platform}/${file}`] = sha(file.endsWith(".pbxproj") ? withoutRandomIds(data.toString()) : data);
    }
  return parts;
}

/** JavaScript travels in the update. React Native also makes native code from the files that describe a native module or view. */
const JAVASCRIPT = /\.(?:[cm]?[jt]sx?|flow|map)$/;
const DESCRIBES_NATIVE = /(?:^|\/)Native[^/]*$|NativeComponent\.[^/]+$/;
const NOT_BUILT = /(?:^|\/)(?:node_modules|build|tests?|__tests__|androidTest)\/|\.md$/;

/** Whether a file of a native package or module can end up in the native app. */
export const isNative = (file) => !NOT_BUILT.test(file) && (!JAVASCRIPT.test(file) || DESCRIBES_NATIVE.test(file));

/** The content of a package's native files: it also shows a patch that keeps the version. */
export function packageHash(dir) {
  return sha(
    files(dir, isNative)
      .map((f) => `${f} ${sha(readFileSync(join(dir, f)))}\n`)
      .join(""),
  );
}

/** The packages and modules linked into the app, from the sources of a fingerprint: name, platforms and content. */
export function linkedParts(app, sources) {
  const found = new Map();
  for (const { type, filePath, reasons } of sources) {
    const linked = reasons.filter((r) => /autolinking(?:android|ios)$/i.test(r));
    if (type === "contents" || (linked.length === 0 && !reasons.includes("package:react-native"))) continue;
    // A package is named by its package.json, one of our modules by its android or ios folder.
    const dir = dirname(join(app, filePath));
    const platforms = found.get(dir) ?? new Set();
    for (const r of linked) platforms.add(/android$/i.test(r) ? "android" : "ios");
    found.set(dir, platforms);
  }
  const parts = {};
  for (const [dir, platforms] of found) {
    const { name, version = "" } = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
    parts[`package ${name}`] = [version, ...[...platforms].sort(), packageHash(dir)].filter(Boolean).join(" ");
  }
  return parts;
}

/** The environment of an official build: none of the settings that make another app of it, and a stand-in for Firebase's file. */
export function officialEnv(env, googleServices) {
  const kept = Object.entries(env).filter(([name]) => !/^(?:CADENZA|EXPO|EAS)_/.test(name));
  return { ...Object.fromEntries(kept), CI: "1", EXPO_NO_TELEMETRY: "1", EXPO_OFFLINE: "1", CADENZA_GOOGLE_SERVICES_FILE: googleServices };
}

/** Every release has its own version, and the runtime version is what the comparison decides: both sides get the same. */
export function withoutVersions(appJson) {
  const { expo, ...rest } = JSON.parse(appJson);
  return JSON.stringify({ ...rest, expo: { ...expo, version: "0.0.0", runtimeVersion: "0.0.0" } });
}

async function nativeSide(app) {
  if (existsSync(join(app, "android")) || existsSync(join(app, "ios")))
    throw new Error(`${app} already has native projects: give it a fresh copy`);
  const load = createRequire(join(app, "package.json"));
  const from = (name, parent) => load.resolve(name, { paths: [dirname(load.resolve(`${parent}/package.json`))] });
  const tmp = mkdtempSync(join(tmpdir(), "native-side-"));
  try {
    const google = join(tmp, "google-services.json");
    writeFileSync(google, "{}");
    process.env = officialEnv(process.env, google);
    writeFileSync(join(app, "app.json"), withoutVersions(readFileSync(join(app, "app.json"), "utf8")));
    // Before the projects exist: a fingerprint of an app that has them leaves its settings out.
    const { sources } = await load(from("@expo/fingerprint", "expo")).createFingerprintAsync(app, {
      platforms: ["android", "ios"],
      silent: true,
    });
    const expo = join(dirname(load.resolve("expo/package.json")), "bin/cli");
    // Its messages go to stderr: stdout is the answer.
    execFileSync(process.execPath, [expo, "prebuild", "--no-install", "--platform", "all"], { cwd: app, stdio: ["ignore", 2, 2] });
    const hermes = JSON.parse(readFileSync(from("hermes-compiler/package.json", "react-native"), "utf8"));
    // An update is code compiled for one version of the engine.
    return { ...projectParts(app), ...linkedParts(app, sources), "package hermes-compiler": hermes.version };
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
}

if (process.argv[1] && basename(process.argv[1]) === basename(fileURLToPath(import.meta.url))) {
  process.stdout.write(JSON.stringify(await nativeSide(process.argv[2]), null, 1));
}
