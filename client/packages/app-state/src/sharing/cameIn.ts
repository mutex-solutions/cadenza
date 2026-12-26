/** The owner's message when somebody can open an artifact they shared, as the server's notification says it. */
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { GATHER_MS, LATE_MS, type Arrival } from "./received.ts";
import { personLabel } from "./wording.ts";

/**
 * Hears a source's changes and shows "Khoa can now open “Offer”". The event also says that somebody left or that a link
 * changed, so the list of people decides: who came in at that moment. source names where, or "" while there is only one.
 */
export function comingIn(client: Pick<Client, "call">, show: (a: Arrival) => void, source: () => string): (e: ChangeEvent) => void {
  const heard = new Set<string>();
  /** By artifact: who may have come in, and when. */
  const waiting = new Map<string, Map<string, number>>();
  const tell = async (id: string) => {
    const came = waiting.get(id);
    waiting.delete(id);
    const { people } = await client.call("sharing", { params: { id } });
    const now = people.filter((p) => p.person && p.state === "in" && !p.closed && p.at === came?.get(p.person.id));
    const [first] = now;
    if (!first?.person) return;
    const { thread } = await client.call("thread-view", { params: { id } });
    const who = now.length === 1 ? personLabel(first.person) : `${now.length} people`;
    const on = source() && ` on ${source()}`;
    show({ text: `${who} can now open “${thread.title || "Untitled"}”${on}`, artifact: id, title: thread.title });
  };
  return ({ kind, thread, ref, at }) => {
    const key = `${thread} ${ref} ${at}`;
    if (kind !== "sharing.changed" || !thread || !ref || heard.has(key) || Date.now() - at > LATE_MS) return;
    heard.add(key);
    const others = waiting.get(thread);
    if (others) return void others.set(ref, at);
    waiting.set(thread, new Map([[ref, at]]));
    // A list that can't be read says nothing: the row shows how many can open it.
    setTimeout(() => void tell(thread).catch(() => undefined), GATHER_MS);
  };
}
