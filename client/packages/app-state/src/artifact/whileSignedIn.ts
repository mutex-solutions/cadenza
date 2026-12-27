// A client that stops asking once its person signed out: a save tries again by itself, and the next try would go out as
// whoever is signed in by then.
import { PlainError, type Client } from "@cadenza/app-transport";

/** still: whether the person the words are of is signed in all the same. Asked just before every request, and when one fails. */
export function whileSignedIn(client: Client, still: () => boolean): Client {
  const over = () => new PlainError("You signed out, so nothing else will be sent.");
  const call: Client["call"] = async (...args) => {
    if (!still()) throw over();
    try {
      return await client.call(...args);
    } catch (e) {
      throw still() ? e : over();
    }
  };
  return { ...client, call };
}
