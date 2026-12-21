// mockdata serve owns the temporary database, mail sink and CLI homes. Keep its credentials out of the report.
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { createClient } from "@cadenza/app-transport";
import { test as base } from "@playwright/test";
import { mockdataBin } from "../paths.ts";

interface World {
  url: string;
  token: string;
  ids: Record<string, string>;
}

async function serve(name: string, use: (world: World) => Promise<void>) {
  const dir = await mkdtemp(join(tmpdir(), "ui-"));
  const file = join(dir, "ids.json");
  const proc = spawn(mockdataBin(), ["serve", "--world", name, "--ids", file], { stdio: ["ignore", "pipe", "inherit"] });
  const closed = once(proc, "close");
  try {
    for await (const line of createInterface({ input: proc.stdout })) {
      if (line !== "Serving until Ctrl-C.") continue;
      const { server, owner_password, artifacts, skipped } = JSON.parse(await readFile(file, "utf8"));
      if (skipped?.length) throw new Error(`Incomplete ${name} world: ${skipped.length} skipped`);
      const client = createClient({ baseUrl: server });
      const { token } = await client.call("login", { body: { password: owner_password } });
      if (!token) throw new Error("The seeded owner needs a passkey");
      await use({ url: server, token, ids: artifacts });
      return;
    }
    throw new Error(`mockdata stopped before seeding ${name}`);
  } finally {
    proc.kill();
    await closed;
    await rm(dir, { recursive: true, force: true });
  }
}

export const test = base.extend<object, { world: World; empty: World; dense: World }>({
  dense: [({}, use) => serve("dense", use), { scope: "worker", timeout: 240_000 }],
  world: [({}, use) => serve("default", use), { scope: "worker" }],
  empty: [({}, use) => serve("empty", use), { scope: "worker" }],
});
