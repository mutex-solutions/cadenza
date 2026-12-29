/** Share → Send a copy, and telling people about a page, for one or many: one call each, and what didn't go out stays in the field with its reason. */
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { PeopleSettings, Person, SendsLeft, SentCopy } from "@cadenza/app-transport/api";
import type { NameLine } from "../names/nameLine.ts";
import type { PeopleList, PersonBox } from "../people/peopleList.ts";
import { askServer } from "../serverFeatures.ts";
import { validEmail } from "./recipient.ts";
import type { ShareCopies } from "./watchCopies.ts";

/** Names, in the order sent. */
export interface SendResult {
  sent: string[];
  failed: string[];
  /** Those of failed whose answer was lost: the copy may have gone out, and the next press finds out. */
  lost?: string[];
  /** Those of failed whose copy may have gone out, where asking again could send it twice. */
  unsure?: string[];
  /** Asking those of lost again can't reach anybody twice, also after the field is gone. */
  harmless?: boolean;
  /** This server sends no email, so somebody hears of it only in their Cadenza. */
  noMail?: boolean;
  /** It stopped at your own @name, and the line above Send says why. */
  named?: boolean;
}

/** Too many went to @names nobody has: no @name gets through for now, but an email still does. */
const endsNames = (e: unknown): boolean => e instanceof ApiError && e.reason === "nobody_too_often";

/** Nobody after this one would get through either: no connection, signed out, asked too often, or the other server is away. */
function endsAll(e: unknown): boolean {
  return e instanceof ApiError && !endsNames(e) && (e.offline || e.unauthorized || e.rateLimited || e.kind === "unavailable");
}

/** No answer from the server, or none from the one the copy goes through: it may have gone out. */
const uncertain = (e: unknown): boolean => e instanceof ApiError && !e.neverSent && (e.offline || e.kind === "unavailable");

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

const ASK_AGAIN = "The server didn't respond, so it may have arrived. Press Send again: no one gets it twice.";
const MAY_HAVE = "It may have arrived. Press Send again: no one gets it twice.";
const LOOK_FIRST = "This may have gone out. Look at the copies first. To send it again, remove the name and add it.";
const LOOK_ELSEWHERE =
  "This may have gone out through another source. Look at the copies first. To send it through this one, remove the name and add it.";
const ELSEWHERE = "This was meant for another source. To send it through this one, remove the name and add it.";

/** The source it goes through, and as whom. */
interface Way {
  hostId: string;
  /** The source picked by hand; anything else means hostId is only what is left to choose from. */
  chosen?: string;
  /** Whether the destination still has the connection this press began with, after any waits. */
  current?: () => boolean;
  /** The @name it goes out under. */
  line: NameLine;
}

/** What one person gets. */
interface Gift {
  /** sendId is the same for every try of one send. */
  give: (box: PersonBox, as: { as?: string }, batch: Batch, sendId: string) => Promise<{ version?: number; no_mail?: boolean }>;
  /** Given again it is a second one, unless the server knows the send by its id. Telling somebody twice changes nothing. */
  twice: boolean;
}

/** Sends to one person after the other, and keeps how each went. */
class Sending {
  readonly sent: string[] = [];
  readonly unsure: string[] = [];
  noMail = false;
  /** It stopped at your own @name. */
  named = false;
  /** Why no @name gets through any more. */
  private noNames: unknown;
  private readonly lost: Unanswered;

  constructor(
    private readonly client: Pick<Client, "call">,
    private readonly people: PeopleList,
    private readonly batch: Batch,
    private readonly way: Way,
    private readonly gift: Gift,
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
    if (this.gift.twice && this.lost.has(this.way.hostId, box.name)) {
      const known = await askServer(this.client, "send-once", true);
      if (known === undefined) {
        this.people.failed(box.id, ASK_AGAIN);
        return false;
      }
      if (!known) {
        this.lost.drop(this.way.hostId, box.name);
        this.hold(box);
        return true;
      }
    }
    if (this.way.current && !this.way.current()) return false;
    try {
      await this.send(box, as);
      return true;
    } catch (e) {
      if (await this.way.line.refused(e, this.way.hostId, as.as ?? "")) {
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
    const { hostId, chosen } = this.way;
    const first = meant.get(box.name);
    if (first !== undefined && first !== hostId) {
      if (this.gift.twice && this.lost.has(first, box.name)) {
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

  private async send(box: PersonBox, as: { as?: string }): Promise<void> {
    const { batch, way } = this;
    const got = await this.gift.give(box, as, batch, this.lost.id(way.hostId, box.name) ?? box.id);
    batch.version ||= got.version;
    this.lost.drop(way.hostId, box.name);
    this.noMail ||= !!got.no_mail;
    if (!this.sent.length) way.line.sent(way.hostId, as.as ?? "");
    this.sent.push(box.name);
    this.people.done(box.id);
  }

  private async refused(box: PersonBox, e: unknown): Promise<void> {
    const { lost, people } = this;
    const { hostId } = this.way;
    if (uncertain(e)) {
      lost.add(hostId, box.name, lost.id(hostId, box.name) ?? box.id);
      if (this.gift.twice && (await askServer(this.client, "send-once")) === false) {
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
      ({ name }) => !this.sent.includes(name) && !this.unsure.includes(name) && this.lost.has(this.way.hostId, name),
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
 * One call for everybody in the field, under the @name the line shows. A name that is refused stops it: who was not
 * reached stays in the field, and the line says why. `first` runs once somebody can be reached; when it fails nobody
 * gets anything. Undefined when there is nobody, or it is sending already.
 */
export async function giveEach(
  client: Pick<Client, "call">,
  people: PeopleList,
  way: Way,
  gift: Gift & { version?: number; first?: () => Promise<void> },
): Promise<SendResult | undefined> {
  if (people.getState().busy) return undefined;
  people.add();
  const ready = people.ready();
  const [first] = ready;
  if (!first) return undefined;
  const { line } = way;
  const batch = batchOf(people, gift.version);
  // Those that may have a copy go first: only their answer says which version it is.
  const mayHave = (b: PersonBox) => unansweredOf(people).has(way.hostId, b.name);
  const boxes = [...ready.filter(mayHave), ...ready.filter((b) => !mayHave(b))];
  const sending = new Sending(client, people, batch, way, gift);
  // Also those this press doesn't get to.
  for (const { name } of ready) if (!batch.meant.has(name)) batch.meant.set(name, way.hostId);
  // Before anything is awaited: who gets it is who was in the field at the press.
  people.busy(true);
  let lost: string[];
  try {
    const as = await line.begin(way.hostId).catch((e: unknown) => {
      people.failed(first.id, errorLine(e));
      return null;
    });
    if (as === undefined) sending.named = true;
    if (as) {
      await gift.first?.();
      for (const box of boxes) if (!(await sending.to(box, as))) break;
    }
  } finally {
    lost = sending.unanswered(ready);
    line.end();
    people.busy(false);
    // Everybody has it: who is typed by now gets a Send of their own.
    if (!people.getState().boxes.length) batches.delete(people);
  }
  const { sent, unsure, noMail } = sending;
  const { error, look } = line.getState();
  const named = sending.named && !!(error || look);
  return {
    sent,
    failed: ready.map((b) => b.name).filter((name) => !sent.includes(name)),
    ...(lost.length ? { lost, ...(gift.twice ? {} : { harmless: true }) } : {}),
    ...(unsure.length ? { unsure } : {}),
    ...(noMail ? { noMail } : {}),
    ...(named ? { named } : {}),
  };
}

/** Sends a copy to everybody in the field. */
export function sendCopies(
  client: Pick<Client, "call">,
  people: PeopleList,
  { id, version, first, ...way }: Way & { id: string; version?: number; first?: () => Promise<void> },
): Promise<SendResult | undefined> {
  return giveEach(client, people, way, {
    version,
    first,
    twice: true,
    // A try whose answer was lost and the next one have one id, so they make one copy.
    give: (box, as, batch, sendId) =>
      client.call("copy-send", {
        params: { id },
        body: { to: box.name, host_id: way.hostId || undefined, version: batch.version, send_id: sendId, ...as },
      }),
  });
}

/** A batch belongs to one connection. A server that comes back starts a new one. */
export class PageConnections {
  private readonly live = new Map<string, object>();

  update(hosts: ShareCopies["hosts"]): void {
    const connected = new Set(hosts.filter((h) => !h.disconnected).map((h) => h.id));
    for (const id of this.live.keys()) if (!connected.has(id)) this.live.delete(id);
    for (const id of connected) if (!this.live.has(id)) this.live.set(id, {});
  }

  current(hostId: string): () => boolean {
    const start = this.live.get(hostId);
    return () => !hostId || (!!start && this.live.get(hostId) === start);
  }
}

/**
 * Tells everybody in the field about a public page: its id, or what makes it once it is known that somebody can be told.
 * hostId is the source the page is on.
 */
export function tellPeople(
  client: Pick<Client, "call">,
  people: PeopleList,
  { page, hostId, line, current }: Way & { page: string | (() => Promise<string>) },
): Promise<SendResult | undefined> {
  let id = "";
  // The page is on one source, so whoever is in the field is told through that one.
  return giveEach(
    client,
    people,
    { hostId, chosen: hostId, line, current },
    {
      twice: false,
      first: async () => {
        id = typeof page === "string" ? page : await page();
      },
      give: async (box, as) => {
        const { no_mail } = await client.call("publish-tell", { params: { id }, body: { to: box.name, ...as } });
        return { no_mail };
      },
    },
  );
}

const who = (names: string[]): string => (names.length === 1 ? names.join() : `${names.length} people`);

export function copiesSentLine({ sent, noMail }: SendResult, hasReceipt = false): string {
  if (!sent.length) return "";
  return [!hasReceipt && `Sent to ${who(sent)}`, noMail && "No email sent: this server doesn't send email"].filter(Boolean).join(". ");
}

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
    const next = result.harmless ? "Open Share to send it again: no one gets it twice." : "Open Share and look at the copies first.";
    if (either.length) lines.push(`It may have reached ${some(either)}. ${next}`);
    return lines.join(" ");
  }
  // Said once: about a name that was refused, the line above Send has the reason and what to do.
  if (failed.length && !result.named) lines.push(`Not sent to ${who(failed)}.`);
  if (lost.length) lines.push(`It may have reached ${who(lost)}. Press Send again: no one gets it twice.`);
  if (unsure.length) lines.push(`It may have reached ${who(unsure)}: look at the copies first.`);
  return lines.join(" ");
}

/** The row that leads to the copies people have: "To thu@example.com · version 3", "To 3 people". */
export function copiesSentCount(copies: readonly (Pick<SentCopy, "to" | "version"> & { audience?: string })[]): string {
  const sent = copies.filter((c) => c.audience !== "link");
  const links = copies.length - sent.length;
  const people = new Set(sent.map((c) => c.to ?? ""));
  const [only] = sent;
  const to = only && people.size === 1 ? `To ${only.to || "one person"} · version ${only.version}` : `To ${people.size} people`;
  return [only && to, links && `${links} ${links === 1 ? "link" : "links"}`].filter(Boolean).join(" · ");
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
  `${server} is an older server: anyone with the invite link can take the copy, even if it was forwarded.`;

/** Whether an email address is among those it would go to now. Only those can become invites. */
export const hasEmails = (people: PeopleList): boolean => people.next().some(validEmail);

/**
 * Said before sending, when not everybody can be reached now. It never says who of them has an account: every
 * email address counts as an invite.
 */
export function limitLine(people: PeopleList, hostId: string, left: SendsLeft | undefined): string {
  if (hostId || !left) return "";
  const { copies, invites } = left;
  const next = people.next();
  if (!next.length) return "";
  if (!copies) return "Hourly limit reached. Try again later.";
  const lines: string[] = [];
  if (next.length > copies) lines.push(`You can send ${copies} more this hour. The rest stay here.`);
  if (next.filter(validEmail).length > invites)
    lines.push(`${invites || "No"} email ${invites === 1 ? "invitation" : "invitations"} left today. Use @names for the rest.`);
  return lines.join(" ");
}

/**
 * Said quietly before sending something that opens with an account only, where nobody new gets one by signing in. It says
 * so for every email address, so it never tells who has one.
 */
export const accountFirstLine = (
  people: PeopleList,
  hostId: string,
  { accountFirst, admin }: Pick<ShareCopies, "accountFirst" | "admin">,
): string =>
  !hostId && accountFirst && hasEmails(people)
    ? `New people need an account here first. ${admin ? "Invite them under Admin → Users." : "Ask an admin to invite them."}`
    : "";
