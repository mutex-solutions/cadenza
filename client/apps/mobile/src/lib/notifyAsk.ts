// When the library speaks of notifications on this phone: it asks once for each source that could send them, and says
// once that Android or iOS stopped them. Nothing here asks the phone's system for anything.
import { PlainError } from "@cadenza/app-transport";

/**
 * What the phone remembers of the person's answer for one source.
 * later: Not now, for good. off: turned off by the person. told: on, and they know that the phone's settings stop them.
 */
export type NotifyAnswer = "later" | "off" | "told";

export const parseNotifyAnswer = (text: string | null): NotifyAnswer | null =>
  text === "later" || text === "off" || text === "told" ? text : null;

/** The phone's settings stop notifications: only they help. */
export class NotAllowed extends PlainError {}

/** What the phone keeps about notifications from one source. */
export interface NotifyKept {
  /** registered: the server has this phone. wanted: they were on when this person's sign-in ended. */
  record: "registered" | "wanted" | null;
  answer: NotifyAnswer | null;
}

/**
 * Where notifications from one source stand on this phone. This is the one place that says what each means:
 *
 * | State   | How it came to be                                             | The library's card | Registered by itself |
 * | ------- | ------------------------------------------------------------- | ------------------ | -------------------- |
 * | never   | nobody decided, or nobody can say why the server dropped it   | asks once          | no                   |
 * | on      | turned on                                                     | -                  | when it must be      |
 * | back    | on when the sign-in ended, and the same person is back        | says why it fails  | yes                  |
 * | blocked | on or back, but the phone's settings stop them (systemLimit)  | says so once       | once allowed         |
 * |         | (one that was never asked, as after installing again, is never) | asks once          | no                   |
 * | later   | Not now                                                       | never              | no                   |
 * | off     | turned off here, or this phone was removed on another device  | never              | no                   |
 *
 * A sign-out keeps the state: on becomes back, later and off stay. Somebody else who signs in starts at never. A phone
 * the server lost stays on and is registered again (pushRegistration.ts tells it from a removed one). Where the server
 * can't send, nothing is asked and nothing is forgotten. While Allow notifications is off on this phone, every source
 * keeps its state, nothing is registered and the library says nothing.
 * @internal Exported for its tests.
 */
export type NotifyState = "never" | "on" | "back" | "blocked" | "later" | "off";

/** Why the phone lets nothing through: somebody refused, or nobody was ever asked. false: it does let them through. */
export type Stopped = false | "refused" | "untouched";

export const stoppedBy = (limit: { blocked: boolean; untouched?: boolean } | null): Stopped =>
  limit?.blocked ? (limit.untouched ? "untouched" : "refused") : false;

/** @internal */
export function notifyState({ record, answer }: NotifyKept, blocked: Stopped): NotifyState {
  if (record && blocked === "untouched") return "never";
  if (record) return blocked ? "blocked" : record === "wanted" ? "back" : "on";
  return answer === "later" || answer === "off" ? answer : "never";
}

/** One signed-in source, as the phone knows it. */
export interface NotifySource extends NotifyKept {
  id: string;
  /** Whether it can send to this phone; asked only when that matters. */
  canSend: () => Promise<boolean>;
  /** Registers it again, for one that is back; null when that worked, or when nobody can tell now. */
  fault: () => Promise<NotifyFault | null>;
}

/** Why notifications that are on don't reach this phone, though it was registered again a moment ago. */
export type NotifyFault = "disconnected" | "relay" | "nopush";

export type NotifyCard =
  | { kind: "ask"; source: string }
  | { kind: "blocked"; sources: string[] }
  | { kind: "fault"; source: string; fault: NotifyFault }
  | { kind: "mended"; source: string };

/** The one card to show, or null. */
export async function pickNotifyCard(list: readonly NotifySource[], blocked: Stopped): Promise<NotifyCard | null> {
  const at = (state: NotifyState) => list.filter((s) => notifyState(s, blocked) === state);
  const stopped = at("blocked");
  if (stopped.length) {
    const untold = stopped.filter((s) => s.answer !== "told").map((s) => s.id);
    // Who knows that the system stops them isn't asked about another source: it would end at the same wall.
    return untold.length ? { kind: "blocked", sources: untold } : null;
  }
  const faults = await Promise.all(at("back").map(async (s) => ({ source: s.id, fault: await s.fault() })));
  for (const { source, fault } of faults) if (fault) return { kind: "fault", source, fault };
  const open = at("never");
  const can = await Promise.all(open.map((s) => s.canSend()));
  const first = open.find((_, i) => can[i]);
  return first ? { kind: "ask", source: first.id } : null;
}
