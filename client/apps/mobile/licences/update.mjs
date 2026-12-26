// Writes code.txt, the npm packages in the app's code, from the code of both apps as a release has it:
//   node apps/mobile/licences/update.mjs
// Then `make notices` writes the licences the app shows. android.txt has its own command: android-parts.gradle.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const app = join(here, "..");
const expo = join(dirname(createRequire(join(app, "package.json")).resolve("expo/package.json")), "bin/cli");
const tmp = mkdtempSync(join(tmpdir(), "licences-"));
try {
  const parts = join(tmp, "code");
  const platforms = ["android", "ios"];
  execFileSync(
    process.execPath,
    [expo, "export", ...platforms.flatMap((p) => ["--platform", p]), "--no-bytecode", "--no-minify", "--output-dir", join(tmp, "app")],
    { cwd: app, stdio: "inherit", env: { ...process.env, CI: "1", CADENZA_LICENCE_PARTS: parts } },
  );
  const packages = new Set(platforms.flatMap((p) => readFileSync(`${parts}.${p}`, "utf8").split("\n")));
  writeFileSync(join(here, "code.txt"), [...packages].sort().join("\n") + "\n");
  console.log(`${packages.size} packages in licences/code.txt`);
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
