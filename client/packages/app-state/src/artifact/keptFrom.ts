// Which canvas a draft that is gone became. The server may keep a version of it just before it is deleted, and nothing in
// the answer says so; the server's log of changes does.
import type { Client } from "@cadenza/app-transport";
import { isGone } from "./draftTexts.ts";

/** The canvas that was made of the draft and is still there. Rejects when the server can't be asked. */
export async function keptFrom(client: Client, draftId: string): Promise<string | undefined> {
  let canvas: string | undefined;
  for (let after = 0; ;) {
    const page = await client.call("events", { query: { after } });
    canvas = page.events.findLast((e) => e.ref === draftId && e.thread)?.thread ?? canvas;
    if (!page.events.length || page.last <= after) break;
    after = page.last;
  }
  return canvas && (await isThere(client, canvas)) ? canvas : undefined;
}

/** Whether a canvas is still there. Rejects when the server can't be asked. */
export async function isThere(client: Client, canvas: string): Promise<boolean> {
  try {
    await client.call("thread-view", { params: { id: canvas } });
    return true;
  } catch (e) {
    if (isGone(e)) return false;
    throw e;
  }
}
