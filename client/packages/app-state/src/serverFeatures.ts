// What a server says it can do. The apps talk to servers older than themselves, so what only newer ones do is asked first.
import type { Client } from "@cadenza/app-transport";

type Feature = "delete-with-copies" | "undo-deny";

const known = new WeakMap<object, readonly string[]>();

/** Whether the server names the feature. One that can't be asked counts as no, and is asked again the next time. */
export async function serverHas(client: Pick<Client, "call">, feature: Feature): Promise<boolean> {
  if (known.get(client)?.includes(feature)) return true;
  try {
    const features = (await client.call("version")).features ?? [];
    // A no is asked again: the server may be updated while the app is open.
    known.set(client, features);
    return features.includes(feature);
  } catch {
    return false;
  }
}
