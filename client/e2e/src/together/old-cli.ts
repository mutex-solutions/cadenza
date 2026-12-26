import { existsSync } from "node:fs";
import { join } from "node:path";

/** The releases whose CLI people still run beside this server; scripts/e2e-together.sh fetches them. */
export const oldReleases = ["v0.3.1", "v0.3.3"] as const;

/** The CLI of an earlier release, as it was published. */
export function oldCli(release: (typeof oldReleases)[number]): string {
  const path = join(process.env.CADENZA_E2E_OLD_CLI ?? "", release, "cadenza");
  if (!process.env.CADENZA_E2E_OLD_CLI || !existsSync(path)) {
    throw new Error(`the CLI of ${release} is missing: run scripts/e2e-together.sh, which fetches it`);
  }
  return path;
}

/** The release whose web app a browser tab may still have open beside this server. */
export const oldWebRelease = "v0.3.8";

/** The server of that release, as it was published: its web app is inside it. */
export function oldServer(): string {
  const path = join(process.env.CADENZA_E2E_OLD_CLI ?? "", oldWebRelease, "cadenza-server");
  if (!process.env.CADENZA_E2E_OLD_CLI || !existsSync(path)) {
    throw new Error(`the server of ${oldWebRelease} is missing: run scripts/e2e-together.sh, which fetches it`);
  }
  return path;
}
