/** Copies and public pages people sent you: the message when some arrive, and taking one out of your library. The same on the web and the phone. */
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent, SharedItem } from "@cadenza/app-transport/api";
import type { Deleted } from "../artifact/remove.ts";
import { serverHas } from "../serverFeatures.ts";
import { personLabel } from "./wording.ts";

/**
 * What people sent you, also the public pages they told you about. Pages only from a server that has all of it: there
 * each row can be reported and removed as a copy can.
 */
export async function receivedItems(client: Pick<Client, "call">, from = ""): Promise<SharedItem[]> {
  const pages = await serverHas(client, "give");
  return (await client.call("shared", { query: { ...(from ? { from } : {}), ...(pages ? { pages } : {}) } })).items;
}

/** What the message says. One copy has a link to open; several only say so. */
export interface Arrival {
  text: string;
  link?: string;
  title?: string;
}

/**
 * Copies that arrive within this time are one message.
 * @internal Exported for its tests.
 */
export const GATHER_MS = 400;
/** One that arrived longer ago, heard of only now, is no news: the library shows it. */
const LATE_MS = 60 * 60 * 1000;

function arrivalOf(items: SharedItem[], source: string): Arrival | null {
  const [first] = items;
  if (!first) return null;
  const who = personLabel(first.from);
  const on = source ? ` on ${source}` : "";
  if (items.length === 1)
    return { text: `${who} shared “${first.title || "Untitled"}” with you${on}`, link: first.link, title: first.title };
  const one = items.every((i) => i.from.id === first.from.id);
  return { text: one ? `${who} shared ${items.length} things with you${on}` : `${items.length} things were shared with you${on}` };
}

/**
 * Hears a source's changes and shows a message when someone you always accept shared something. The list says who and
 * what: opening the copy to find out would tell its sender that you opened it. source names where, and says "" while
 * there is only one.
 */
export function arrivals(client: Pick<Client, "call">, show: (a: Arrival) => void, source: () => string): (e: ChangeEvent) => void {
  const heard = new Set<string>();
  let waiting = new Set<string>();
  const tell = async () => {
    const ids = waiting;
    waiting = new Set();
    const items = await receivedItems(client);
    const arrival = arrivalOf(
      items.filter((i) => ids.has(i.id) && i.state === "accepted"),
      source(),
    );
    if (arrival) show(arrival);
  };
  return (e) => {
    if (e.kind !== "copy.shared" || !e.ref || heard.has(e.ref) || Date.now() - e.at > LATE_MS) return;
    heard.add(e.ref);
    waiting.add(e.ref);
    // A list that can't be read says nothing: the library shows the copy once the source answers again.
    if (waiting.size === 1) setTimeout(() => void tell().catch(() => undefined), GATHER_MS);
  };
}

/** Whether the server can take a copy out of your library. */
export const canRemoveReceived = (client: Pick<Client, "call">): Promise<boolean> => serverHas(client, "remove-received");

/** Takes a copy someone sent you out of your library. Undo brings it back; the sender hears of neither. */
export async function removeReceived(client: Client, id: string, title = ""): Promise<Deleted> {
  await client.call("shared-remove", { params: { id } });
  const name = `“${title || "Untitled"}”`;
  return {
    message: `Removed ${name} from your library`,
    undo: async () => {
      await client.call("shared-undo", { params: { id } });
      return `${name} is back`;
    },
  };
}
