/** What people sent you and which of it waits for an answer. The library asks before its rows show, so this file brings no wording along (bundle budget). */
import type { Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { askServerHas, heardHas } from "../serverFeatures.ts";

/**
 * What people sent you, also the public pages they told you about and the artifacts they opened to you. Each only from
 * a server that has all of it: there a page can be reported and removed as a copy can, and an artifact be left. Fails
 * when the server can't say, or they would seem gone.
 */
export async function receivedItems(client: Pick<Client, "call">, from = ""): Promise<SharedItem[]> {
  const pages = await askServerHas(client, "give");
  const what = heardHas(client, "share") && "copy,page,original";
  return (await client.call("shared", { query: { ...(from && { from }), ...(pages && { pages }), ...(what && { what }) } })).items;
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
