// The npm packages whose native code is linked into the apps, and the pods they ask for that npm does not bring, as JSON.
//   node licences/linked.mjs
// Nothing is built: Expo's autolinking says what a build would link.
import { execFileSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const app = join(dirname(fileURLToPath(import.meta.url)), "..");
const load = createRequire(join(app, "package.json"));

/** The pods a podspec asks for, without the ones its tests need. A pod's part ("React-Core/Default") counts as the pod. */
export const podsAskedFor = (podspec) =>
  [...podspec.matchAll(/^\s*(\w+)\.dependency\(?\s*["']([^"'/]+)/gm)]
    .filter(([, spec]) => !spec.startsWith("test"))
    .map(([, , pod]) => pod);

/** Every podspec in a package, by the name of its pod. */
const podspecs = (dir) =>
  readdirSync(dir, { recursive: true })
    .filter((f) => f.endsWith(".podspec") && !f.includes("node_modules"))
    .map((f) => [basename(f, ".podspec"), readFileSync(join(dir, f), "utf8")]);

function linked() {
  const expo = dirname(load.resolve("expo/package.json"));
  const cli = join(dirname(load.resolve("expo-modules-autolinking/package.json", { paths: [expo] })), "bin/expo-modules-autolinking.js");
  const ask = (command, platform) =>
    JSON.parse(
      execFileSync(process.execPath, [cli, command, "--platform", platform, "--json"], { cwd: app, encoding: "utf8", maxBuffer: 1 << 26 }),
    );
  const dirs = new Set([dirname(load.resolve("react-native/package.json"))]);
  const pods = new Set();
  const rootOf = (dir) => {
    for (let at = dir; ; at = dirname(at))
      try {
        if (JSON.parse(readFileSync(join(at, "package.json"), "utf8")).name) return at;
      } catch (e) {
        if (at === dirname(at)) throw e;
      }
  };
  for (const platform of ["android", "ios"]) {
    for (const m of ask("resolve", platform).modules)
      for (const at of m.projects?.map((p) => p.sourceDir) ?? m.pods.map((p) => p.podspecDir)) dirs.add(rootOf(at));
    for (const d of Object.values(ask("react-native-config", platform).dependencies)) if (d.platforms[platform]) dirs.add(d.root);
  }
  // Our own modules are in the app's folder.
  const theirs = [...dirs].filter((d) => /[\\/]node_modules[\\/]/.test(d));
  const specs = [...dirs].flatMap(podspecs);
  const own = new Set(specs.map(([pod]) => pod));
  for (const [, text] of specs) for (const pod of podsAskedFor(text)) if (!own.has(pod)) pods.add(pod);
  return {
    packages: theirs
      .map((dir) => ({ dir, ...pick(JSON.parse(readFileSync(join(dir, "package.json"), "utf8"))) }))
      .sort((a, b) => (a.name < b.name ? -1 : 1)),
    pods: [...pods].sort(),
  };
}

const pick = ({ name, version }) => ({ name, version });

if (process.argv[1] === fileURLToPath(import.meta.url)) process.stdout.write(JSON.stringify(linked(), null, 1) + "\n");
