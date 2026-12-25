/** Reading the server's numbered change log page by page (`events?after=N`), for polling. */
import type { Event as ChangeEvent } from "../api.gen.ts";
import type { Client } from "../client.ts";

const PAGE = 500;

/** The number of the newest change, found by reading the whole log. */
export async function newestChange(client: Client): Promise<number> {
  let after = 0;
  for (;;) {
    const page = await client.call("events", { query: { after } });
    after = page.last;
    if (page.events.length < PAGE) return after;
  }
}

/** Reads every change after the cursor, page by page, until onPage returns false; "reset" when the server no longer has them. */
export async function readChanges(
  client: Client,
  cursor: () => number,
  onPage: (events: ChangeEvent[], last: number) => unknown,
): Promise<"done" | "reset"> {
  for (;;) {
    const page = await client.call("events", { query: { after: cursor() } });
    if (page.reset) return "reset";
    if (onPage(page.events, page.last) === false || page.events.length < PAGE) return "done";
  }
}
