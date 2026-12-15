import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

/** The e2e package folder (web/e2e). */
export const e2eDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");

/** The repository root, where `make` builds the server and the CLI. */
export const repoRoot = resolve(e2eDir, "../..");

/** Where the binaries are: bin/ after `make web build`, or CADENZA_E2E_BIN. */
export const binDir = process.env.CADENZA_E2E_BIN ?? join(repoRoot, "bin");

/** Scratch space for the servers and fake machines of a run (gitignored; /tmp is often small). */
export const scratchDir = process.env.CADENZA_E2E_TMP ?? join(e2eDir, ".tmp");

export const serverBin = () => join(binDir, "cadenza-server");
export const cliBin = () => join(binDir, "cadenza");
