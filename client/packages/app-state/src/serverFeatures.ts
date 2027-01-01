// What a server says it can do. The apps talk to servers older than themselves, so what only newer ones do is asked first.
import type { Client } from "@cadenza/app-transport";
import type { LinkPlaces, Version } from "@cadenza/app-transport/api";

/** Not agent-keys: an answer about keys can be taken back while it is on its way, so only keysKnown (keys/switch.ts) says it. */
export type Feature =
  | "templates"
  | "template-titles"
  | "drawings"
  | "delete-with-copies"
  | "editing"
  | "notes"
  | "put-back"
  | "undo-deny"
  | "questions"
  | "agent-publishing"
  | "one-setting"
  | "one-sso-setting"
  | "remove-received"
  | "send-once"
  /** Files with answers and comments that are sent together. */
  | "queued-files"
  | "several-links"
  | "give"
  | "mentions"
  | "member-agents"
  | "invite-resend"
  | "share";

/** What is kept of an answer. places: where the server's links point, null when it is too old to say. */
interface Said {
  features: readonly string[];
  places: LinkPlaces | null;
}

/**
 * What a server said, by its client. Each read has a number from when it was sent: at is the one the word is from, and
 * a read sent before it changes nothing any more, however late it answers.
 */
interface Heard {
  sent: number;
  /** The last answer. A read that fails later takes nothing away. */
  known?: { at: number } & Said;
  /** How the last read ended: null when it got no answer. */
  latest?: { at: number; features: readonly string[] | null };
  /** The read that who asks meanwhile gets the answer of. */
  shared?: { at: number; answer: Promise<Version> };
}

const heard = new WeakMap<object, Heard>();
type Hears = (features: readonly string[] | undefined) => void;
const listening = new WeakMap<object, Set<Hears>>();

function heardOf(client: object): Heard {
  const h = heard.get(client) ?? { sent: 0 };
  heard.set(client, h);
  return h;
}

/** Gives a read its number, and returns how to say what came of it. */
function sending(client: object): (said: Said | null) => void {
  const h = heardOf(client);
  const at = ++h.sent;
  return (said) => {
    if (h.shared?.at === at) h.shared = undefined;
    if (said && at > (h.known?.at ?? 0)) h.known = { at, ...said };
    if (at < (h.latest?.at ?? 0)) return;
    h.latest = { at, features: said?.features ?? null };
    listening.get(client)?.forEach((f) => f(said?.features));
  };
}

/**
 * Asks the server now what it is. The only place that asks a source: what it says, or that it gave no answer, reaches
 * every screen, but never undoes what a read sent later learned. For who must not get the answer to an earlier question.
 */
export function readVersion(client: Pick<Client, "call">): Promise<Version> {
  const tell = sending(client);
  return client.call("version").then(
    (v) => {
      tell({ features: v.features ?? [], places: v.links_at ?? null });
      return v;
    },
    (e: unknown) => {
      tell(null);
      throw e;
    },
  );
}

/**
 * What the server says it is. Asked by several at once, as at the start of the phone app, it is one request, unless
 * another read was sent since.
 */
export function askVersion(client: Pick<Client, "call">): Promise<Version> {
  const h = heardOf(client);
  if (h.shared?.at === h.sent) return h.shared.answer;
  const answer = readVersion(client);
  h.shared = { at: h.sent, answer };
  return answer;
}

/** @internal Exported for its tests: the server just said what it can do. */
export function heardFeatures(client: object, features: readonly string[] = []): void {
  sending(client)({ features, places: null });
}

/**
 * Calls hears with what the server says it can do each time it says so, whoever asked, and with undefined when it was
 * asked and gave no answer: for what must go from an open screen once the server has it no more. Returns how to stop.
 */
export function whenHeard(client: object, hears: Hears): () => void {
  const all = listening.get(client) ?? new Set();
  listening.set(client, all.add(hears));
  return () => void all.delete(hears);
}

/** Calls hears each time the server says what it can do, with whether it names the feature. Returns how to stop. */
export const whenHas = (client: object, feature: Feature, hears: (has: boolean) => void) =>
  whenHeard(client, (features) => features && hears(features.includes(feature)));

/**
 * Whether the server names the feature. Throws when it can't be asked: for what is only safe once that is known.
 * again: an earlier yes doesn't count, for the server may have been replaced by an older one since.
 */
export async function askServerHas(client: Pick<Client, "call">, feature: Feature, again = false): Promise<boolean> {
  if (!again && heard.get(client)?.known?.features.includes(feature)) return true;
  // A no is asked again: the server may be updated while the app is open.
  return ((await askVersion(client)).features ?? []).includes(feature);
}

/** Whether the server names the feature; undefined when it can't be asked. again: as for askServerHas. */
export async function askServer(client: Pick<Client, "call">, feature: Feature, again = false): Promise<boolean | undefined> {
  try {
    return await askServerHas(client, feature, again);
  } catch {
    return undefined;
  }
}

/** Whether the server named the feature when it was last asked, without asking now; undefined when it never answered. */
export function heardHas(client: object, feature: Feature): boolean | undefined {
  return lastAnswer(client)?.includes(feature);
}

/** What the server last answered that it can do, though it may have been asked in vain since. */
export function lastAnswer(client: object): readonly string[] | undefined {
  return heard.get(client)?.known?.features;
}

/** Where the server last said its links point; null when it is too old to say, undefined when it never answered. */
export function lastPlaces(client: object): LinkPlaces | null | undefined {
  return heard.get(client)?.known?.places;
}

/** Calls changed when lastPlaces may be another: the server was asked what it is. Returns how to stop. */
export const whenPages = (client: object, changed: () => void) => whenHeard(client, () => changed());

/**
 * What the server said it can do the last time it was asked: null when it gave no answer then, undefined when nobody
 * asked yet. For what an earlier yes is not enough.
 */
export function lastHeard(client: object): readonly string[] | null | undefined {
  return heard.get(client)?.latest?.features;
}

/** Whether the server names the feature. One that can't be asked counts as no, and is asked again the next time. */
export async function serverHas(client: Pick<Client, "call">, feature: Feature): Promise<boolean> {
  return (await askServer(client, feature)) ?? false;
}
