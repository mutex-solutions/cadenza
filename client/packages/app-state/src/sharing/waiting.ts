/** What people sent you and which of it waits for an answer. The library asks before its rows show, so this file brings no wording along (bundle budget). */
import type { Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { askServerHas } from "../serverFeatures.ts";

/**
 * What people sent you, also the public pages they told you about. Pages only from a server that has all of it: there
 * each row can be reported and removed as a copy can. Fails when the server can't say, or its pages would seem gone.
 */
export async function receivedItems(client: Pick<Client, "call">, from = ""): Promise<SharedItem[]> {
  const pages = await askServerHas(client, "give");
  return (await client.call("shared", { query: { ...(from ? { from } : {}), ...(pages ? { pages } : {}) } })).items;
}

/** The copies sent to you that wait for an answer, newest first. */
export function shareRequests(items: SharedItem[]): SharedItem[] {
  return items.filter((i) => i.state === "request").sort((a, b) => b.created_at - a.created_at);
}

const SHARE_EVENTS = new Set(["share.requested", "share.decided", "copy.shared", "copy.taken_back", "shared.changed"]);

/** Whether an event may change what people shared with you: something arrived, was answered, changed, or was taken back. */
export function shareEvent(kind: string): boolean {
  return SHARE_EVENTS.has(kind);
}
