// A client that stops asking once its person signed out: a save tries again by itself, and the next try would go out as
// whoever is signed in by then.
import type { Client } from "@cadenza/app-transport";

/** still: whether the person the words are of is signed in all the same. Asked just before every request. */
export function whileSignedIn(client: Client, still: () => boolean): Client {
  const call: Client["call"] = (...args) =>
    still() ? client.call(...args) : Promise.reject(new Error("You signed out, so nothing more is sent."));
  return { ...client, call };
}
