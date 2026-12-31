/** What this device knows of a request: what it was about shows only once it was checked against the computer's pin. */
import { joined, showsLetter, visibleText } from "@cadenza/app-transport/keyText";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import type { KeyParts, SignedRequest } from "./parts.ts";
import { oneRoom, ownWords } from "./plan.ts";

/**
 * Why nothing of a request shows but its computer, time and state. compare: its words were not compared here. changed:
 * they were, and it comes from another lock now. removed: its computer was removed, or paired anew since.
 */
type Veil = "compare" | "changed" | "removed" | "update" | "broken";

export interface KnownRow {
  row: KeyRequestRow;
  /** The computer, as it was called when its words were compared; until then as the server calls it. */
  computer: string;
  /** Only what was checked. Missing exactly when there is a veil. */
  request?: SignedRequest;
  veil?: Veil;
  /** It passed every check but its time: nothing may be sent for it. */
  late?: boolean;
}

const NAME_LETTERS = 60;
const letters = new RegExp(`${joined.source}|.`, "gu");

/** Keep an emoji together, even at the end of a long name. */
export function plainName(text: string): string {
  let name = "";
  let left = NAME_LETTERS;
  for (const [part] of text.matchAll(letters)) {
    if (!visibleText(part) || (part === " " && (!name || name.endsWith(" ")))) continue;
    left -= Array.from(part).length;
    if (left < 0) break;
    name += part;
  }
  return name.trim();
}

/**
 * A computer's name as it may stand on a screen that asks for trust. An agent may have proposed it, so it has the rules
 * of the agent's own name: it stands in quotes, and one without a letter that shows isn't one. Its id is Cadenza's word.
 */
export function computerName(name: string, machine: string): string {
  const own = ownWords(plainName(name)).trim();
  const id = plainName(machine);
  return showsLetter(own) && own !== id ? `“${own}”` : id || "?";
}

/** A request with the agent's own words as they may stand on a screen. What is sealed is still for the signed bytes. */
const shown = (request: SignedRequest): SignedRequest => ({
  ...request,
  agent: oneRoom(request.agent) || "?",
  why: ownWords(oneRoom(request.why)),
  fields: request.fields.map((field) => ({ ...field, label: ownWords(oneRoom(field.label)) || field.kind })),
});

/**
 * Checks a row against what this device keeps, and forgets the pin of a computer that was removed. One that only has
 * another lock keeps its pin: that is how this device knows that it changed, until the person compares anew.
 */
export async function knowRow(tools: KeyParts, server: string, account: string, row: KeyRequestRow, now: number): Promise<KnownRow> {
  const { crypto, pins, store } = tools;
  const place = { server, account, machine: row.machine };
  const pin = await pins.readPin(store, place);
  const checked = crypto.checkRequest(row.request, row.sig, pin, { ...place, id: row.id }, now);
  const request = "request" in checked ? shown(checked.request) : undefined;
  const removed = row.removed || (!!request && request.helper !== row.helper_id);
  // Whatever this device kept was a removed one's. Where the server doesn't say that the computer has none any more, only
  // the signature does: it passed with the pin of the one that was removed.
  if (row.gone || (row.removed && request)) await pins.deletePin(store, place);
  if (removed) return { row, computer: computerName(row.name, row.machine), veil: "removed" };
  const computer = computerName(pin?.name ?? row.name, row.machine);
  // The same key for another user has other words than the ones that were compared here.
  if (pin && row.user && row.user !== pin.user) return { row, computer, veil: "changed" };
  if (request) return { row, computer, request, late: !checked.ok };
  const why = checked.ok ? undefined : checked.why;
  const broken = why === "signature" || why === "malformed";
  return { row, computer, veil: broken ? "broken" : why === "update" || why === "changed" ? why : "compare" };
}
