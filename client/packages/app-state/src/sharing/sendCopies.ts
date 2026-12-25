/** Share → Send to a person, for one or many: one call each, and what didn't go out stays in the field with its reason. */
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { SendsLeft } from "@cadenza/app-transport/api";
import type { PeopleList, PersonBox } from "../people/peopleList.ts";
import { validEmail } from "./recipient.ts";

/** Names, in the order sent. */
export interface SendResult {
  sent: string[];
  failed: string[];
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

/** Sends a copy to everybody in the field. Undefined when there is nobody, or it is sending already. */
export async function sendCopies(
  client: Pick<Client, "call">,
  people: PeopleList,
  what: { id: string; hostId: string; version?: number },
): Promise<SendResult | undefined> {
  if (people.getState().busy) return undefined;
  people.add();
  const boxes = people.ready();
  if (!boxes.length) return undefined;
  const send = ({ id, name }: PersonBox) =>
    client.call("copy-send", {
      params: { id: what.id },
      body: { to: name, host_id: what.hostId || undefined, version: what.version, send_id: id },
    });
  const sent: string[] = [];
  people.busy(true);
  try {
    for (const box of boxes) {
      const error = await sendOne(people, box, send);
      if (!error) sent.push(box.name);
      else if (endsAll(error)) break;
    }
  } finally {
    people.busy(false);
  }
  return { sent, failed: boxes.map((b) => b.name).filter((name) => !sent.includes(name)) };
}

const who = (names: string[]): string => (names.length === 1 ? names.join() : `${names.length} people`);

export const copiesSentLine = ({ sent }: SendResult): string => (sent.length ? `Sent to ${who(sent)}` : "");

/** Who didn't get it, or "" when everybody did. Closed: the field is gone, so it names them. */
export function copiesNotSentLine(result: SendResult, closed = false): string {
  const { failed } = result;
  if (!failed.length) return "";
  if (closed) return `Not sent to ${failed.length > 3 ? who(failed) : failed.join(", ")}. Open Share to try again.`;
  const sent = copiesSentLine(result);
  return `${sent && `${sent}. `}Not sent to ${who(failed)}: still in the field.`;
}

/** Send, or how many it goes to when that is more than one. */
export const sendLabel = (n: number): string => (n > 1 ? `Send to ${n}` : "Send");

/**
 * Said before sending, when not everybody can be reached now. It never says who of them has an account: an invite is
 * needed only for those who don't.
 */
export function limitLine(people: PeopleList, hostId: string, left: SendsLeft | undefined): string {
  const { copies, invites } = (!hostId && left) || USUAL;
  const n = people.count();
  if (!n) return "";
  const typed = people.getState().typed;
  const emails = people.ready().filter((b) => validEmail(b.name)).length + (validEmail(typed) ? 1 : 0);
  const lines: string[] = [];
  if (n > copies)
    lines.push(
      copies ? `Only ${copies} of these can go out this hour. The rest stay in the field.` : "No more copies can go out this hour.",
    );
  if (emails > invites)
    lines.push(`People without an account get an invite, and ${invites ? `at most ${invites} more` : "no more"} can go out today.`);
  return lines.join(" ");
}
