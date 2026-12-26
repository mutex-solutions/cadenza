/** Agents publishing by themselves: whether this server lets them, and what the apps say about it. */
import type { Client } from "@cadenza/app-transport";
import type { AgentPublishing, SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { askServerHas, serverHas } from "../serverFeatures.ts";
import { addressOf } from "./destinations.ts";
import { removeCopyAsk } from "./wording.ts";

type Caller = Pick<Client, "call">;

const last = new WeakMap<object, { on?: boolean }>();
const listeners = new WeakMap<object, Set<(on: boolean) => void>>();

/** What agents may publish without asking, or undefined on a server where they can't or that didn't answer. */
export async function agentPublishing(client: Caller): Promise<AgentPublishing | undefined> {
  const answer = last.get(client) ?? {};
  last.set(client, answer);
  if (!(await serverHas(client, "agent-publishing")) || last.get(client) !== answer) return undefined;
  try {
    const now = await client.call("agent-publishing");
    if (last.get(client) !== answer) return undefined;
    answer.on = now.on;
    for (const tell of listeners.get(client) ?? []) tell(now.on);
    return now;
  } catch {
    return undefined;
  }
}

/** Tells every new answer from this server, so a line on the screen follows a switch beside it. Returns how to stop. */
export function onAgentsPublish(client: Caller, tell: (on: boolean) => void): () => void {
  const all = listeners.get(client) ?? new Set();
  listeners.set(client, all.add(tell));
  return () => void all.delete(tell);
}

/** The last answer from this server, so the line about links is there at once and nothing moves under your finger. */
export function agentsPublished(client: Caller): boolean {
  return last.get(client)?.on ?? false;
}

/** A different account will use this client. Discard pending answers as well as the last one. */
export function forgetAgentPublishing(client: Caller): void {
  last.delete(client);
  listeners.delete(client);
}

/** The links agents made that are still there; none on a server without the list. Fails when it can't be asked. */
export async function agentLinks(client: Caller): Promise<SentCopy[]> {
  if (!(await askServerHas(client, "agent-publishing"))) return [];
  return (await client.call("agent-links")).copies;
}

/** A link's place: its name, or its address once it is not connected any more. */
function placeOf(c: SentCopy): string {
  return c.host || addressOf(c.link ?? "");
}

/** Who made a link, where it is and what it shows: "Codex on laptop · Mutex · version 2 · keeps up to date". */
export function agentLinkLine(c: SentCopy, machines: readonly { id: string; name: string }[]): string {
  const machine = machines.find((m) => m.id === c.machine_id)?.name;
  const who = agentLabel(c.sent_by ?? "") || "An agent";
  // Nothing reaches a place that is gone, so its link can't keep up.
  const synced = c.sync === "auto" && c.host ? "keeps up to date" : "";
  return [machine ? `${who} on ${machine}` : who, placeOf(c), `version ${c.version}`, synced].filter(Boolean).join(" · ");
}

/** What Unpublish asks. hosts are the places this server publishes to now; undefined while they aren't known. */
export function removeAgentLinkAsk(c: SentCopy, hosts: readonly ShareHost[] | undefined): string {
  const host = hosts?.find((h) => h.id === c.host_id);
  const gone = !!hosts && !!c.host_id && (!host || !!host.disconnected);
  return removeCopyAsk(c, placeOf(c) || "Its source", gone);
}

export const agentPublishWords = {
  /** Beside every Allow for reading: on one agent's request, for one artifact, and for many. */
  alsoLinks: {
    request: "It can also publish pages anyone can open.",
    artifact: "Agents that can read it can also publish it.",
    many: "Agents that can read something can also publish it.",
  },
  switchHint: "Agents can put anything they can open online, without asking you. Off: they ask first.",
  /** For a server where agents publish only their own work. */
  switchHintOwn: "Agents can publish what they made. Publishing yours always needs your OK first.",
  noticeTitle: "Agents can now publish",
  noticeBody:
    "An agent that can open something can also publish it for anyone with the link, without asking you. That includes what you let agents read before this update. Their pages are listed in Settings → Sharing.",
  noticeOk: "OK",
  linksTitle: "Pages agents published",
  linksNone: "No agent has published anything.",
  linkRemove: "Unpublish",
  linkRemoveAsk: "Unpublish this page?",
};

/** The notice's switch for one place: "Agents may publish to Mutex". */
export function agentSwitchLabel(host: { name: string; url: string }): string {
  return `Agents may publish to ${host.name || host.url}`;
}
