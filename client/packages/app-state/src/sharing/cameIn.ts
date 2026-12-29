/** The owner's message when somebody can open an artifact they shared, as the server's notification says it. */
import { type Client, seenLetters, serverNow } from "@cadenza/app-transport";
import type { Event as ChangeEvent, MentionQuestion, SharedWith, TraceLine } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { personKey, removePersonWords, setSharePerson, sharedName } from "./sharePeople.ts";
import { GATHER_MS, LATE_MS, type Arrival } from "./received.ts";
import { personLabel } from "./wording.ts";

const MENTION = "mention-shared:";

/** A long title would push the person and the action off a small screen: a notice shows its first words. */
const TITLE = 40;
function shortTitle(title: string): string {
  const letters = seenLetters(title);
  if (letters.length <= TITLE) return title;
  const cut = letters.slice(0, TITLE).join("");
  const whole = letters[TITLE] === " " ? cut : cut.slice(0, cut.lastIndexOf(" ") + 1) || cut;
  return `${whole.trimEnd()}…`;
}

/** An invitation on another artifact can settle a question here. Only
 * recheck for a person we are asking about, never infer a decision. */
export function mentionsChanged(e: ChangeEvent, id: string, waiting: MentionQuestion[]): boolean {
  return e.kind === "sharing.changed" && (e.thread === id || waiting.some((q) => q.by_kind === "agent" && e.ref === MENTION + q.person.id));
}

/** What the owner's own @names in the text did, in one message, and how to take it back. */
function invitedByName(client: Pick<Client, "call">, id: string, title: string, people: SharedWith[]): Pick<Arrival, "text" | "undo"> {
  const [first] = people;
  const who = people.length === 1 && first ? sharedName(first) : `${people.length} people`;
  const waits = people.some((p) => p.state === "invited");
  return {
    text: waits ? `Invited ${who} to “${title}”` : `Shared “${title}” with ${who}`,
    undo: async () => {
      for (const p of people) await setSharePerson(client, id, personKey(p), { removed: true });
      return people.length === 1 && first ? removePersonWords(first).done : `Removed ${who}`;
    },
  };
}

/**
 * Hears a source's changes and shows "Khoa joined “Offer”". The event also says that somebody left or that a link
 * changed, so the list of people decides: who came in at that moment. An event that names only the artifact can be your own
 * @name in its text, which the trace tells apart from what you gave in Share. source names where, or "" while there is
 * only one.
 */
export function comingIn(client: Pick<Client, "call">, show: (a: Arrival) => void, source: () => string): (e: ChangeEvent) => void {
  const heard = new Set<string>();
  /** By artifact: who may have come in, and when; under its own id, when you may have invited somebody. */
  const waiting = new Map<string, Map<string, number>>();
  const given = new Map<string, Set<number>>();
  const tell = async (id: string) => {
    const came = waiting.get(id);
    const times = given.get(id);
    waiting.delete(id);
    given.delete(id);
    if (!came) return;
    const { people, role, owner } = await client.call("sharing", { params: { id } });
    const mentions =
      role === "owner"
        ? people.filter((p) => {
            if (!p.person || p.closed) return false;
            const at = came.get(MENTION + p.person.id);
            return at !== undefined && (p.state === "in" || (p.state === "invited" && p.at === at));
          })
        : [];
    const maybe = role === "owner" && times ? people.filter((p) => p.person && !p.closed && times.has(p.at ?? 0)) : [];
    let lines: TraceLine[] | undefined;
    if (mentions.length || maybe.length) lines = (await client.call("trace", { params: { id } }).catch(() => undefined))?.lines;
    const byMention = (p: SharedWith, at?: number) =>
      lines?.find((l) => l.action === "mention_shared" && l.subject_id === p.person?.id && l.at === at);
    const own = maybe.filter((p) => {
      const line = byMention(p, p.at);
      return line?.by_kind === "person" && line.person?.id === owner.id;
    });
    // Always accept sends both events. Keep the actionable message, not a second one about the same person.
    const said = [...mentions, ...own];
    const now = people.filter((p) => p.person && p.state === "in" && !p.closed && p.at === came.get(p.person.id) && !said.includes(p));
    if (!now.length && !said.length) return;
    const { thread } = await client.call("thread-view", { params: { id }, query: { view: "summary" } });
    const title = shortTitle(thread.title || "Untitled");
    const on = source() && ` on ${source()}`;
    const [first] = now;
    if (first?.person) {
      const who = now.length === 1 ? personLabel(first.person) : `${now.length} people`;
      show({ text: `${who} joined “${title}”${on}`, artifact: id, title: thread.title });
    }
    if (own.length) {
      const { text, undo } = invitedByName(client, id, title, own);
      show({ text: text + on, artifact: id, title: thread.title, undo });
    }
    for (const p of mentions) {
      const person = p.person;
      if (!person) continue;
      const line = byMention(p, came.get(MENTION + person.id));
      const who = line?.by_kind === "agent" && line.agent ? agentLabel(line.agent) : "Your agent";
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
    if (kind !== "sharing.changed" || !thread || !ref || heard.has(key) || serverNow() - at > LATE_MS) return;
    heard.add(key);
    if (ref === thread) given.set(thread, (given.get(thread) ?? new Set()).add(at));
    const others = waiting.get(thread);
    if (others) return void others.set(ref, at);
    waiting.set(thread, new Map([[ref, at]]));
    // A list that can't be read says nothing: the row shows how many can open it.
    setTimeout(() => void tell(thread).catch(() => undefined), GATHER_MS);
  };
}
