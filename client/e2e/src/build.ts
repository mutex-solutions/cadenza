import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync } from "node:fs";
import { cliBin, repoRoot, scratchDir, serverBin } from "./paths.ts";

/**
 * Playwright's global setup: builds the web app into the server binary and
 * builds the CLI (`make web build`), so every run tests the code as it is.
 * CI builds once in its own step and sets CADENZA_E2E_PREBUILT=1.
 */
export default function build(): void {
  mkdirSync(scratchDir, { recursive: true });
  // A mode stack (CADENZA_E2E_MODE) was built by its script; the CLI is reused from bin/.
  if (process.env.CADENZA_E2E_PREBUILT === "1" || process.env.CADENZA_E2E_MODE) {
    for (const bin of [serverBin(), cliBin()]) {
      if (!existsSync(bin)) throw new Error(`CADENZA_E2E_PREBUILT is set but ${bin} is missing: run \`make web build\` first`);
    }
    return;
  }
  execFileSync("make", ["web", "build"], { cwd: repoRoot, stdio: "inherit" });
}
