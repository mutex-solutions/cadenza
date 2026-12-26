/** Share → Send to a person, for one or many: one call each, and what didn't go out stays in the field with its reason. */
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { PeopleSettings, Person, SendsLeft, SentCopy } from "@cadenza/app-transport/api";
import type { PeopleList, PersonBox } from "../people/peopleList.ts";
import { validEmail } from "./recipient.ts";

/** Names, in the order sent. */
export interface SendResult {
  sent: string[];
  failed: string[];
  /** This server sends no email, so somebody hears of it only in their Cadenza. */
  noMail?: boolean;
}

/** A server that says nothing of what is left (an older one, or another one the copies go through) allows this at most. */
const USUAL: SendsLeft = { copies: 60, invites: 20 };

/** Nobody after this one would get through either: no connection, signed out, asked too often, or the other server is away. */
function endsAll(e: unknown): boolean {
  return e instanceof ApiError && (e.offline || e.unauthorized || e.rateLimited || e.kind === "unavailable");
}

/** The box's id names its send, so a try whose answer was lost and the next one make one copy. */
async function sendOne(people: PeopleList, box: PersonBox, send: (box: PersonBox) => Promise<unknown>): Promise<unknown> {
  try {
    await send(box);
    people.done(box.id);
    return undefined;
  } catch (e) {
    const lost = e instanceof ApiError && e.offline;
    // Not found: nobody has this handle, or the first copy was removed since. A new try is a new send.
    const over = e instanceof ApiError && e.kind === "not_found";
    people.failed(box.id, lost ? "The server didn't answer. Press Send again: nobody gets it twice." : errorLine(e), over);
    return e;
  }
}

/**
 * One call for everybody in the field, after `first`; when that fails nobody gets anything. Undefined when there is
 * nobody, or it is sending already.
 */
async function giveEach(
  people: PeopleList,
  send: (box: PersonBox) => Promise<object>,
  first?: () => Promise<void>,
): Promise<SendResult | undefined> {
  if (people.getState().busy) return undefined;
  people.add();
  const boxes = people.ready();
  if (!boxes.length) return undefined;
  const sent: string[] = [];
  let noMail = false;
  // Before anything is awaited: who gets it is who was in the field at the press.
  people.busy(true);
  try {
    await first?.();
    for (const box of boxes) {
      const error = await sendOne(people, box, async (b) => {
        const answer = await send(b);
        noMail ||= "no_mail" in answer && !!answer.no_mail;
      });
      if (!error) sent.push(box.name);
      else if (endsAll(error)) break;
    }
  } finally {
    people.busy(false);
  }
  return { sent, failed: boxes.map((b) => b.name).filter((name) => !sent.includes(name)), ...(noMail ? { noMail } : {}) };
}

/** Sends a copy to everybody in the field. */
export function sendCopies(
  client: Pick<Client, "call">,
  people: PeopleList,
  what: { id: string; hostId: string; version?: number },
): Promise<SendResult | undefined> {
  return giveEach(people, ({ id, name }) =>
    client.call("copy-send", {
      params: { id: what.id },
      body: { to: name, host_id: what.hostId || undefined, version: what.version, send_id: id },
    }),
  );
}

/** Tells everybody in the field about a public page: its id, or what makes it once it is known that somebody can be told. */
export function tellPeople(
  client: Pick<Client, "call">,
  people: PeopleList,
  page: string | (() => Promise<string>),
): Promise<SendResult | undefined> {
  let id = "";
  return giveEach(
    people,
    ({ name }) => client.call("publish-tell", { params: { id }, body: { to: name } }),
    async () => {
      id = typeof page === "string" ? page : await page();
    },
  );
}

const who = (names: string[]): string => (names.length === 1 ? names.join() : `${names.length} people`);

export const copiesSentLine = ({ sent, noMail }: SendResult): string =>
  sent.length ? `Sent to ${who(sent)}${noMail ? ". No email went out: this server sends none" : ""}` : "";

/** Who didn't get it, or "" when everybody did. Closed: the field is gone, so it names them. */
export function copiesNotSentLine(result: SendResult, closed = false): string {
  const { failed } = result;
  if (!failed.length) return "";
  if (closed) return `Not sent to ${failed.length > 3 ? who(failed) : failed.join(", ")}. Open Share to try again.`;
  const sent = copiesSentLine(result);
  return `${sent && `${sent}. `}Not sent to ${who(failed)}: still in the field.`;
}

/** The row that leads to the copies people have: "To thu@example.com · version 3", "To 3 people". */
export function copiesSentCount(copies: readonly Pick<SentCopy, "to" | "version">[]): string {
  const people = new Set(copies.map((c) => c.to ?? ""));
  const [only] = copies;
  return only && people.size === 1 ? `To ${only.to || "one person"} · version ${only.version}` : `To ${people.size} people`;
}

/** The most people offered beside the field. */
const LATELY = 5;

/** Those with an account here you gave something to, or always accept from; never anybody else. */
export function latelyGivenTo(p: Pick<PeopleSettings, "contacts" | "blocked"> & { sent_to?: Person[] }): Person[] {
  const blocked = new Set(p.blocked.map((x) => x.id));
  // sent_to is missing from a server before 0.3.1.
  const all = new Map([...(p.sent_to ?? []), ...p.contacts].filter((x) => x.handle && !blocked.has(x.id)).map((x) => [x.id, x]));
  return [...all.values()].slice(0, LATELY);
}

/** Send, or how many it goes to when that is more than one. */
export const sendLabel = (n: number): string => (n > 1 ? `Send to ${n}` : "Send");

/** Said before an email address goes to a server from before an invite was for one address only. */
export const openInviteLine = (server: string): string =>
  `${server} is an older server: whoever has the link of an invite can take the copy, also when it was forwarded.`;

/** Whether an email address is among those it would go to now. Only those can become invites. */
export const hasEmails = (people: PeopleList): boolean => people.next().some(validEmail);

/**
 * Said before sending, when not everybody can be reached now. It never says who of them has an account: an invite is
 * needed only for those who don't.
 */
export function limitLine(people: PeopleList, hostId: string, left: SendsLeft | undefined): string {
  const { copies, invites } = (!hostId && left) || USUAL;
  const next = people.next();
  const n = next.length;
  if (!n) return "";
  const emails = next.filter(validEmail).length;
  const lines: string[] = [];
  if (n > copies)
    lines.push(
      copies ? `Only ${copies} of these can go out this hour. The rest stay in the field.` : "No more copies can go out this hour.",
    );
  if (emails > invites)
    lines.push(`People without an account get an invite, and ${invites ? `at most ${invites} more` : "no more"} can go out today.`);
  return lines.join(" ");
}
