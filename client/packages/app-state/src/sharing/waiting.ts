/** What people sent you and which of it waits for an answer. The library asks before its rows show, so this file brings no wording along (bundle budget). */
import type { Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { serverHas } from "../serverFeatures.ts";

/**
 * What people sent you, also the public pages they told you about. Pages only from a server that has all of it: there
 * each row can be reported and removed as a copy can.
 */
export async function receivedItems(client: Pick<Client, "call">, from = ""): Promise<SharedItem[]> {
  const pages = await serverHas(client, "give");
  return (await client.call("shared", { query: { ...(from ? { from } : {}), ...(pages ? { pages } : {}) } })).items;
}

/** The copies sent to you that wait for an answer, newest first. */
export function shareRequests(items: SharedItem[]): SharedItem[] {
  return items.filter((i) => i.state === "request").sort((a, b) => b.created_at - a.created_at);
}

const SHARE_EVENTS = new Set(["share.requested", "share.decided", "copy.shared", "shared.changed"]);

/** Whether an event may change the share requests: one arrived or was answered, or an admin took one down. */
export function shareEvent(kind: string): boolean {
  return SHARE_EVENTS.has(kind);
}
