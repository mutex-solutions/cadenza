// What a server says it can do. The apps talk to servers older than themselves, so what only newer ones do is asked first.
import type { Client } from "@cadenza/app-transport";
import type { Version } from "@cadenza/app-transport/api";
import { retryDelay } from "./retry.ts";

type Feature =
  | "templates"
  | "drawings"
  | "delete-with-copies"
  | "editing"
  | "notes"
  | "put-back"
  | "undo-deny"
  | "questions"
  | "agent-publishing"
  | "one-setting"
  | "remove-received"
  | "send-once"
  /** Files with answers and comments that are sent together. */
  | "queued-files"
  | "several-links"
  | "give"
  | "mentions"
  | "member-agents"
  | "share";

const known = new WeakMap<object, readonly string[]>();
const asking = new WeakMap<object, Promise<Version>>();

/** What the server says it is. Asked by several at once, as at the start of the phone app, it is one request. */
export function askVersion(client: Pick<Client, "call">): Promise<Version> {
  const under = asking.get(client);
  if (under) return under;
  const now = client
    .call("version")
    .then((v) => {
      heardFeatures(client, v.features);
      return v;
    })
    .finally(() => asking.delete(client));
  asking.set(client, now);
  return now;
}

/** The server just said what it can do, as an answer to something else. */
export function heardFeatures(client: object, features: readonly string[] = []): void {
  known.set(client, features);
}

/**
 * Whether the server names the feature. Throws when it can't be asked: for what is only safe once that is known.
 * again: an earlier yes doesn't count, for the server may have been replaced by an older one since.
 */
export async function askServerHas(client: Pick<Client, "call">, feature: Feature, again = false): Promise<boolean> {
  if (!again && known.get(client)?.includes(feature)) return true;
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
  return known.get(client)?.includes(feature);
}

/**
 * For what a screen offers: tells whether the server names the feature once it has said so, and asks again while it
 * can't be asked, so a server that restarts is never taken for an older one. Returns how to stop.
 */
export function whenServerSays(client: Pick<Client, "call">, feature: Feature, tell: (yes: boolean) => void): () => void {
  let live = true;
  let later: ReturnType<typeof setTimeout> | undefined;
  const ask = async (tries: number) => {
    const yes = await askServer(client, feature);
    if (!live) return;
    if (yes === undefined) later = setTimeout(() => void ask(tries + 1), retryDelay(tries));
    else tell(yes);
  };
  void ask(0);
  return () => {
    live = false;
    clearTimeout(later);
  };
}

/** Whether the server names the feature. One that can't be asked counts as no, and is asked again the next time. */
export async function serverHas(client: Pick<Client, "call">, feature: Feature): Promise<boolean> {
  return (await askServer(client, feature)) ?? false;
}
