/** Share → Send a copy, for one or many: one call each, and what didn't go out stays in the field with its reason. */
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { SendsLeft } from "@cadenza/app-transport/api";
import type { NameLine } from "../names/nameLine.ts";
import type { PeopleList, PersonBox } from "../people/peopleList.ts";
import { askServer } from "../serverFeatures.ts";
import { validEmail } from "./recipient.ts";

/** Names, in the order sent. */
export interface SendResult {
  sent: string[];
  failed: string[];
  /** Those of failed whose answer was lost: the copy may have gone out, and the next press finds out. */
  lost?: string[];
  /** Those of failed whose copy may have gone out, where asking again could send it twice. */
  unsure?: string[];
  /** It stopped at your own @name, and the line above Send says why. */
  named?: boolean;
}

/** A server that says nothing of what is left (an older one, or another one the copies go through) allows this at most. */
const USUAL: SendsLeft = { copies: 60, invites: 20 };

/** Too many went to @names nobody has: no @name gets through for now, but an email still does. */
const endsNames = (e: unknown): boolean => e instanceof ApiError && e.reason === "nobody_too_often";

/** Nobody after this one would get through either: no connection, signed out, asked too often, or the other server is away. */
function endsAll(e: unknown): boolean {
  return e instanceof ApiError && !endsNames(e) && (e.offline || e.unauthorized || e.rateLimited || e.kind === "unavailable");
}

/** No answer from the server, or none from the one the copy goes through: it may have gone out. */
const uncertain = (e: unknown): boolean => e instanceof ApiError && (e.offline || e.kind === "unavailable");

/** Whether a refusal says what became of an earlier try too. Any other one may come before the server looks for that copy. */
const settles = (e: unknown): boolean => e instanceof ApiError && (e.kind === "not_found" || e.kind === "invalid");

/** The sends without an answer while the field is there: a name removed and added again is still the same send. */
class Unanswered {
  private readonly ids = new Map<string, string>();
  private readonly key = (hostId: string, name: string) => `${hostId} ${name.toLowerCase()}`;

  has = (hostId: string, name: string): boolean => this.ids.has(this.key(hostId, name));
  id = (hostId: string, name: string): string | undefined => this.ids.get(this.key(hostId, name));
  add = (hostId: string, name: string, id: string): void => void this.ids.set(this.key(hostId, name), id);
  drop = (hostId: string, name: string): void => void this.ids.delete(this.key(hostId, name));
}

const waiting = new WeakMap<PeopleList, Unanswered>();

function unansweredOf(people: PeopleList): Unanswered {
  const now = waiting.get(people) ?? new Unanswered();
  waiting.set(people, now);
  return now;
}

/** One Send, until everybody in the field got it: what the next press goes on with. */
interface Batch {
  /** The version everybody gets. With none chosen it is the one the first copy got. */
  version: number | undefined;
  /** The source each name in the field was first sent through: @mai of another one can be somebody else. */
  readonly meant: Map<string, string>;
}

const batches = new WeakMap<PeopleList, Batch>();

/** The batch the people in the field belong to. A field that was emptied starts a new one. */
function batchOf(people: PeopleList, version: number | undefined): Batch {
  const going = batches.get(people);
  if (going) return going;
  const batch: Batch = { version, meant: new Map() };
  batches.set(people, batch);
  const stop = people.subscribe(() => {
    const { boxes, typed } = people.getState();
    // Removed and added again, a name is for the source there is by then.
    for (const name of batch.meant.keys()) if (!boxes.some((b) => b.name === name)) batch.meant.delete(name);
    if (batches.get(people) === batch && (boxes.length || typed)) return;
    stop();
    if (batches.get(people) === batch) batches.delete(people);
  });
  return batch;
}

const ASK_AGAIN = "The server didn't answer, so it may have arrived. Press Send again: nobody gets it twice.";
const MAY_HAVE = "It may have arrived. Press Send again: nobody gets it twice.";
const LOOK_FIRST = "This may have gone out. Look at the copies first. To send it again, remove the name and add it.";
const LOOK_ELSEWHERE =
  "This may have gone out through another source. Look at the copies first. To send it through this one, remove the name and add it.";
const ELSEWHERE = "This was meant for another source. To send it through this one, remove the name and add it.";

/** What to send, and through which source. */
interface What {
  id: string;
  hostId: string;
  /** The source picked by hand; anything else means hostId is only what is left to choose from. */
  chosen?: string;
  /** The @name it goes out under. */
  line: NameLine;
}

/** Sends to one person after the other, and keeps how each went. */
class Sending {
  readonly sent: string[] = [];
  readonly unsure: string[] = [];
  /** It stopped at your own @name. */
  named = false;
  /** Why no @name gets through any more. */
  private noNames: unknown;
  private readonly lost: Unanswered;

  constructor(
    private readonly client: Pick<Client, "call">,
    private readonly people: PeopleList,
    private readonly batch: Batch,
    private readonly what: What,
  ) {
    this.lost = unansweredOf(people);
  }

  /** False when nobody after this one would get through either. */
  async to(box: PersonBox, as: { as?: string }): Promise<boolean> {
    if (this.movedOn(box)) return true;
    if (this.noNames && !validEmail(box.name)) {
      this.people.failed(box.id, errorLine(this.noNames));
      return true;
    }
    if (this.lost.has(this.what.hostId, box.name)) {
      const known = await askServer(this.client, "send-once", true);
      if (known === undefined) {
        this.people.failed(box.id, ASK_AGAIN);
        return false;
      }
      if (!known) {
        this.lost.drop(this.what.hostId, box.name);
        this.hold(box);
        return true;
      }
    }
    try {
      await this.send(box, as);
      return true;
    } catch (e) {
      if (await this.what.line.refused(e, this.what.hostId, as.as ?? "")) {
        // About the sender's name, not about this person.
        this.people.untried(box.id);
        this.named = true;
        return false;
      }
      if (endsNames(e)) this.noNames = e;
      await this.refused(box, e);
      return !endsAll(e);
    }
  }

  /** Holds a box that was meant for another source, until the person says it is for this one. */
  private movedOn(box: PersonBox): boolean {
    const { meant } = this.batch;
    const { hostId, chosen } = this.what;
    const first = meant.get(box.name);
    if (first !== undefined && first !== hostId) {
      if (this.lost.has(first, box.name)) {
        this.hold(box, LOOK_ELSEWHERE);
        return true;
      }
      if (chosen !== hostId) {
        this.people.hold(box.id, ELSEWHERE);
        return true;
      }
    }
    meant.set(box.name, hostId);
    return false;
  }

  /** The box's first id names its send, so a try whose answer was lost and the next one make one copy. */
  private async send({ id, name }: PersonBox, as: { as?: string }): Promise<void> {
    const { batch, what } = this;
    const copy = await this.client.call("copy-send", {
      params: { id: what.id },
      body: { to: name, host_id: what.hostId || undefined, version: batch.version, send_id: this.lost.id(what.hostId, name) ?? id, ...as },
    });
    batch.version ||= copy.version;
    this.lost.drop(what.hostId, name);
    if (!this.sent.length) what.line.sent(what.hostId, as.as ?? "");
    this.sent.push(name);
    this.people.done(id);
  }

  private async refused(box: PersonBox, e: unknown): Promise<void> {
    const { lost, people } = this;
    const { hostId } = this.what;
    if (uncertain(e)) {
      lost.add(hostId, box.name, lost.id(hostId, box.name) ?? box.id);
      if ((await askServer(this.client, "send-once")) === false) {
        lost.drop(hostId, box.name);
        return this.hold(box);
      }
      const why = e instanceof ApiError && e.offline ? ASK_AGAIN : `${errorLine(e)} ${MAY_HAVE}`;
      return people.failed(box.id, why);
    }
    if (settles(e)) lost.drop(hostId, box.name);
    // Not found: nobody has this handle, or the first copy was removed since. A new try is a new send.
    const over = e instanceof ApiError && e.kind === "not_found";
    people.failed(box.id, errorLine(e), over);
  }

  /** Whose answer is still missing. One this press didn't get to says so again: its earlier try may have arrived. */
  unanswered(ready: readonly PersonBox[]): string[] {
    const lost = ready.filter(
      ({ name }) => !this.sent.includes(name) && !this.unsure.includes(name) && this.lost.has(this.what.hostId, name),
    );
    for (const { id } of lost) if (!this.people.getState().boxes.find((b) => b.id === id)?.failed) this.people.failed(id, ASK_AGAIN);
    return lost.map((b) => b.name);
  }

  /** An older server doesn't know the send by its id: asked again, it would send to somebody whose copy was removed since. */
  private hold(box: PersonBox, why = LOOK_FIRST): void {
    this.unsure.push(box.name);
    this.people.hold(box.id, why);
  }
}

/**
 * Sends a copy to everybody in the field, under the @name the line shows. A name that is refused stops it: who was not
 * reached stays in the field, and the line says why. Undefined when there is nobody, or it is sending already.
 */
export async function sendCopies(
  client: Pick<Client, "call">,
  people: PeopleList,
  what: What & { version?: number },
): Promise<SendResult | undefined> {
  if (people.getState().busy) return undefined;
  people.add();
  const ready = people.ready();
  const [first] = ready;
  if (!first) return undefined;
  const { line } = what;
  const batch = batchOf(people, what.version);
  // Those that may have a copy go first: only their answer says which version it is.
  const mayHave = (b: PersonBox) => unansweredOf(people).has(what.hostId, b.name);
  const boxes = [...ready.filter(mayHave), ...ready.filter((b) => !mayHave(b))];
  const sending = new Sending(client, people, batch, what);
  // Also those this press doesn't get to.
  for (const { name } of ready) if (!batch.meant.has(name)) batch.meant.set(name, what.hostId);
  people.busy(true);
  let lost: string[];
  try {
    const as = await line.begin(what.hostId).catch((e: unknown) => {
      people.failed(first.id, errorLine(e));
      return null;
    });
    if (as === undefined) sending.named = true;
    if (as) for (const box of boxes) if (!(await sending.to(box, as))) break;
  } finally {
    lost = sending.unanswered(ready);
    line.end();
    people.busy(false);
    // Everybody has it: who is typed by now gets a Send of their own.
    if (!people.getState().boxes.length) batches.delete(people);
  }
  const { sent, unsure } = sending;
  const { error, look } = line.getState();
  const named = sending.named && !!(error || look);
  const failed = ready.map((b) => b.name).filter((name) => !sent.includes(name));
  return {
    sent,
    failed,
    ...(lost.length ? { lost } : {}),
    ...(unsure.length ? { unsure } : {}),
    ...(named ? { named } : {}),
  };
}

const who = (names: string[]): string => (names.length === 1 ? names.join() : `${names.length} people`);

export const copiesSentLine = ({ sent }: SendResult): string => (sent.length ? `Sent to ${who(sent)}` : "");

/**
 * Who didn't get it, or "" when everybody did. Closed: the field is gone, so it names them. One whose answer was lost is
 * never said not to have it.
 */
export function copiesNotSentLine(result: SendResult, closed = false): string {
  const { lost = [], unsure = [] } = result;
  const failed = result.failed.filter((name) => !unsure.includes(name) && !lost.includes(name));
  const some = (names: string[]) => (names.length > 3 ? who(names) : names.join(", "));
  const lines: string[] = [];
  if (closed) {
    const either = [...lost, ...unsure];
    if (failed.length) lines.push(`Not sent to ${some(failed)}. Open Share to try again.`);
    if (either.length) lines.push(`It may have reached ${some(either)}. Open Share and look at the copies first.`);
    return lines.join(" ");
  }
  // Said once: about a name that was refused, the line above Send has the reason and what to do.
  if (failed.length && !result.named) lines.push(`Not sent to ${who(failed)}.`);
  if (lost.length) lines.push(`It may have reached ${who(lost)}. Press Send again: nobody gets it twice.`);
  if (unsure.length) lines.push(`It may have reached ${who(unsure)}: look at the copies first.`);
  return lines.join(" ");
}

/** Send, or how many it goes to when that is more than one. */
export const sendLabel = (n: number): string => (n > 1 ? `Send to ${n}` : "Send");

/**
 * Said before sending, when not everybody can be reached now. It never says who of them has an account: an invite is
 * needed only for those who don't.
 */
export function limitLine(people: PeopleList, hostId: string, left: SendsLeft | undefined): string {
  const { copies, invites } = (!hostId && left) || USUAL;
  const next = people.next();
  if (!next.length) return "";
  if (!copies) return "No more can go out this hour.";
  const lines: string[] = [];
  if (next.length > copies) lines.push(`Only ${copies} can go out this hour. The rest stay here.`);
  if (next.filter(validEmail).length > invites)
    lines.push(`${invites || "No"} ${invites === 1 ? "invite" : "invites"} left today for people without an account.`);
  return lines.join(" ");
}
