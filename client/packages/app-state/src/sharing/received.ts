/** Copies and public pages people sent you: the message when some arrive, and taking one out of your library. The same on the web and the phone. */
import { type Client, serverNow } from "@cadenza/app-transport";
import type { Event as ChangeEvent, SharedItem } from "@cadenza/app-transport/api";
import type { Deleted } from "../artifact/remove.ts";
import { receivedItems } from "./waiting.ts";
import { personLabel } from "./wording.ts";

/** What the message says. One copy has a link to open; several only say so. */
export interface Arrival {
  text: string;
  link?: string;
  /** One artifact opened to you itself, by its id. */
  artifact?: string;
  /** The owner's shortcut to review and undo an agent's share. */
  mention?: { id: string; action: string };
  /** Your own words in the text invited somebody: takes the invitation back, and says what to show then. */
  undo?: () => Promise<string>;
  title?: string;
}

/** Copies that arrive within this time are one message, and people who come in to an artifact. */
export const GATHER_MS = 400;
/** What happened longer ago, heard of only now, is no news: the library shows it. */
export const LATE_MS = 60 * 60 * 1000;

const cameIn = new WeakMap<object, Set<string>>();
const arrivedAs = (it: Pick<SharedItem, "id" | "created_at">) => `${it.id} ${it.created_at}`;

/** You let yourself in by a link on this device, so its arrival is no news here. The server tells it like any other. */
export function letYourselfIn(client: object, it: Pick<SharedItem, "id" | "created_at">): void {
  const was = cameIn.get(client) ?? new Set();
  cameIn.set(client, was.add(arrivedAs(it)));
}

function arrivalOf(items: SharedItem[], source: string): Arrival | null {
  const [first] = items;
  if (!first) return null;
  const who = personLabel(first.from);
  const on = source ? ` on ${source}` : "";
  if (items.length === 1)
    return {
      text: `${who} shared “${first.title || "Untitled"}” with you${on}`,
      title: first.title,
      ...(first.what === "original" ? { artifact: first.id } : { link: first.link }),
    };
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
  /** What came. For an artifact itself also when: its event says any change of where you stand with it. */
  let waiting = new Map<string, { changedAt?: number }>();
  const tell = async () => {
    const came = waiting;
    waiting = new Map();
    if (!came.size) return;
    const items = await receivedItems(client);
    const arrival = arrivalOf(
      items.filter((i) => {
        const at = came.get(i.id);
        if (cameIn.get(client)?.has(arrivedAs(i))) return false;
        return at && i.state === "accepted" && (i.what === "original" ? i.created_at === at.changedAt : !at.changedAt);
      }),
      source(),
    );
    if (arrival) show(arrival);
  };
  return (e) => {
    if (!e.ref) return;
    // You accepted it yourself: the answer has its own message.
    if (e.kind === "share.decided") return void waiting.delete(e.ref);
    const changed = e.kind === "shared.changed";
    const key = changed ? `${e.ref} ${e.at}` : e.kind === "copy.shared" ? e.ref : "";
    if (!key || heard.has(key) || serverNow() - e.at > LATE_MS) return;
    heard.add(key);
    waiting.set(e.ref, changed ? { changedAt: e.at } : {});
    // A list that can't be read says nothing: the library shows the copy once the source answers again.
    if (waiting.size === 1) setTimeout(() => void tell().catch(() => undefined), GATHER_MS);
  };
}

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
