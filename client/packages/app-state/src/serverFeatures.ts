// What a server says it can do. The apps talk to servers older than themselves, so what only newer ones do is asked first.
import type { Client } from "@cadenza/app-transport";

type Feature =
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
  | "give";

const known = new WeakMap<object, readonly string[]>();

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
  const features = (await client.call("version")).features ?? [];
  // A no is asked again: the server may be updated while the app is open.
  heardFeatures(client, features);
  return features.includes(feature);
}

/** Whether the server names the feature; undefined when it can't be asked. again: as for askServerHas. */
export async function askServer(client: Pick<Client, "call">, feature: Feature, again = false): Promise<boolean | undefined> {
  try {
    return await askServerHas(client, feature, again);
  } catch {
    return undefined;
  }
}

/** Whether the server names the feature. One that can't be asked counts as no, and is asked again the next time. */
export async function serverHas(client: Pick<Client, "call">, feature: Feature): Promise<boolean> {
  return (await askServer(client, feature)) ?? false;
}
