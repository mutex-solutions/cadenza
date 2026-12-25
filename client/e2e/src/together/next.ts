import type { Cadenza } from "../fixtures.ts";
import type { Owner } from "../owner.ts";
import type { RunningServer } from "../server.ts";
import type { Agent } from "./agent.ts";
import { expect, test } from "./fixtures.ts";

/** What a server says it can do (features of GET /api/v1/version), for the parts whose cases are written ahead of them. */
export const upcoming = ["editing", "put-back", "agent-publishing", "questions"] as const;
export type Upcoming = (typeof upcoming)[number];

/** The parts this branch has: add one in the change that brings it. CADENZA_E2E_JOINED=editing,… tries them on another build. */
const here: readonly Upcoming[] = ["questions", "editing", "put-back", "agent-publishing"];

/** Parts whose server is here and whose web app is not yet: their cases still wait. Move a name up to `here` when its web part comes. */
export const serverOnly: readonly Upcoming[] = [];

export const joined = (part: Upcoming): boolean => here.includes(part) || (process.env.CADENZA_E2E_JOINED ?? "").split(",").includes(part);

/** A case for a part of the product: listed as waiting (fixme) until that part is joined. */
export function scenario(part: Upcoming, title: string, body: Parameters<typeof test>[2]): void {
  if (joined(part)) test(title, body);
  else test.fixme(title, { annotation: { type: "waits for", description: part } }, body);
}

/** Calls the API as the owner on paths the typed client doesn't know yet; never throws on a refusal. */
export async function asOwner(
  server: RunningServer,
  owner: Owner,
  method: "GET" | "POST" | "DELETE",
  path: string,
  body?: unknown,
): Promise<{ status: number; body: unknown }> {
  const res = await fetch(`${server.url}/api/v1/${path}`, {
    method,
    headers: { Authorization: `Bearer ${owner.token}`, ...(body === undefined ? {} : { "Content-Type": "application/json" }) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  return { status: res.status, body: text ? (JSON.parse(text) as unknown) : undefined };
}

/** The agent asks to edit; the owner allows it through the API, as the button does. */
export async function allowEditing(cadenza: Cadenza, agent: Agent, thread: string): Promise<void> {
  const asked = await agent.run("open", thread, "--edit", "--reason", "I bring your answer in");
  expect(asked.code, asked.stderr).toBe(2);
  const { requests } = await cadenza.owner.client.call("access-requests");
  const decided = await asOwner(cadenza.server, cadenza.owner, "POST", `access-requests/${requests[0]!.id}/decide`, {
    decision: "allow-edit",
  });
  expect(decided.status).toBeLessThan(300);
  const open = await agent.run("open", thread, "--edit");
  expect(open.code, open.stderr).toBe(0);
}
