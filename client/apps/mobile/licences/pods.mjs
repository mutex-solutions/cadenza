// Fails when the iPhone app has a pod from CocoaPods that native.json does not name. The other pods come with npm packages.
//   node licences/pods.mjs ios/Podfile.lock
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

/** The pods a Podfile.lock takes from a spec repository. */
export function podsFromRepos(lock) {
  const section = /^SPEC REPOS:\n((?: .*\n)*)/m.exec(lock)?.[1] ?? "";
  return [...section.matchAll(/^ {4}- "?([^"\n]+)"?$/gm)].map(([, pod]) => pod);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const { pods } = JSON.parse(readFileSync(new URL("native.json", import.meta.url), "utf8"));
  const found = podsFromRepos(readFileSync(process.argv[2], "utf8"));
  // expo-updates always asks for one: none at all means that the file is written differently now.
  if (found.length === 0) throw new Error(`${process.argv[2]} names no pods from a spec repository`);
  const missing = found.filter((pod) => !(pod in pods));
  if (missing.length > 0)
    throw new Error(`The app shows no licence for the pods ${missing.join(", ")}: add them to licences/native.json, then make notices.`);
  console.log(`${found.length} pods, all with their licence`);
}
