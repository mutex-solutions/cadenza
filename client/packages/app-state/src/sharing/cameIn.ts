/** The owner's message when somebody can open an artifact they shared, as the server's notification says it. */
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent, MentionQuestion } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { removePersonWords } from "./sharePeople.ts";
import { GATHER_MS, LATE_MS, type Arrival } from "./received.ts";
import { personLabel } from "./wording.ts";

const MENTION = "mention-shared:";

/** An invitation on another artifact can settle a question here. Only
 * recheck for a person we are asking about, never infer a decision. */
export function mentionsChanged(e: ChangeEvent, id: string, waiting: MentionQuestion[]): boolean {
  return e.kind === "sharing.changed" && (e.thread === id || waiting.some((q) => q.by_kind === "agent" && e.ref === MENTION + q.person.id));
}

/**
 * Hears a source's changes and shows "Khoa joined “Offer”". The event also says that somebody left or that a link
 * changed, so the list of people decides: who came in at that moment. source names where, or "" while there is only one.
 */
export function comingIn(client: Pick<Client, "call">, show: (a: Arrival) => void, source: () => string): (e: ChangeEvent) => void {
  const heard = new Set<string>();
  /** By artifact: who may have come in, and when. */
  const waiting = new Map<string, Map<string, number>>();
  const tell = async (id: string) => {
    const came = waiting.get(id);
    waiting.delete(id);
    if (!came) return;
    const { people, role } = await client.call("sharing", { params: { id } });
    const mentions =
      role === "owner"
        ? people.filter((p) => {
            if (!p.person || p.closed) return false;
            const at = came.get(MENTION + p.person.id);
            return at !== undefined && (p.state === "in" || (p.state === "invited" && p.at === at));
          })
        : [];
    // Always accept sends both events. Keep the actionable message, not a second one about the same person.
    const now = people.filter((p) => p.person && p.state === "in" && !p.closed && p.at === came.get(p.person.id) && !mentions.includes(p));
    if (!now.length && !mentions.length) return;
    const { thread } = await client.call("thread-view", { params: { id }, query: { view: "summary" } });
    const title = thread.title || "Untitled";
    const on = source() && ` on ${source()}`;
    const [first] = now;
    if (first?.person) {
      const who = now.length === 1 ? personLabel(first.person) : `${now.length} people`;
      show({ text: `${who} joined “${title}”${on}`, artifact: id, title: thread.title });
    }
    if (!mentions.length) return;
    const trace = await client.call("trace", { params: { id } }).catch(() => undefined);
    for (const p of mentions) {
      const person = p.person;
      if (!person) continue;
      const at = came.get(MENTION + person.id);
      const line = trace?.lines?.find(
        (l) => l.action === "mention_shared" && l.by_kind === "agent" && l.subject_id === person.id && l.at === at,
      );
      const who = line?.agent ? agentLabel(line.agent) : "Your agent";
      show({
        text: `${who} shared “${title}” with ${personLabel(person)}${on}`,
        artifact: id,
        title: thread.title,
        mention: { id: person.id, action: removePersonWords(p).action },
      });
    }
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
