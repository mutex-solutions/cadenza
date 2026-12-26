// Seeds a running Cadenza stack (scripts/modes/*.sh) with the e2e
// scenario through the real CLI and API: two paired machines, their agent
// sessions' posts, questions and read requests, the owner's uploads and
// canvases, and one shared (exported) artifact. Writes the ids to
// <state>/stack.json; never prints a secret.
//
//   node client/e2e/src/modes/seed-stack.ts <api-url> <state-dir>
//
// The owner's session token is read from <state>/credentials.env.
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { createClient } from "@cadenza/app-transport";
import type { Owner } from "../owner.ts";
import { seedScenario } from "../seed.ts";
import { readCredentials } from "./credentials.ts";

async function main(): Promise<void> {
  const [url, state] = process.argv.slice(2);
  if (!url || !state) throw new Error("usage: seed-stack.ts <api-url> <state-dir>");
  const creds = readCredentials(join(state, "credentials.env"));
  const token = creds["OWNER_TOKEN"];
  if (!token) throw new Error(`OWNER_TOKEN is missing from ${state}/credentials.env`);
  const owner: Owner = { token, client: createClient({ baseUrl: url, token: () => token }) };
  // The screen that asks a new account for its @name would stand before the library in the first spec only.
  await owner.client.call("people-set", { body: { handle_seen: true } });
  const seed = await seedScenario(url, owner, state);
  const share = seed.ids["a1"]!;
  await exportShare(url, token, share);
  const stack = { api: url, machines: Object.keys(seed.machines), ids: seed.ids, questions: seed.questions, own: seed.own, share };
  await writeFile(join(state, "stack.json"), JSON.stringify(stack, null, 2) + "\n");
  console.log(
    `seeded: ${Object.keys(seed.machines).length} machines, ${Object.keys(seed.ids).length} agent artifacts, ` +
      `${Object.keys(seed.questions).length} questions, ${Object.keys(seed.own).length} own artifacts, 1 share`,
  );
}

/** Exports an artifact as a signed .cadenza file: the share someone else opens. */
async function exportShare(url: string, token: string, id: string): Promise<void> {
  const res = await fetch(`${url}/api/v1/artifacts/${id}/export`, {
    method: "POST",
    headers: { authorization: `Bearer ${token}`, "content-type": "application/json" },
    body: "{}",
  });
  if (!res.ok) throw new Error(`export ${id}: ${res.status} ${await res.text()}`);
}

main().catch((e: unknown) => {
  console.error(`seed-stack: ${(e as Error).message}`);
  process.exit(1);
});
