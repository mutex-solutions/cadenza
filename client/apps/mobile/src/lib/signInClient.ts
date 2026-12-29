// Signing in asks only the address it starts at. A server that is at another address by now is asked there from the start.
import { createClient, type Client } from "@cadenza/app-transport";
import { homeFetch, SentAway, sameAddress } from "./homeFetch";

/** Sends what signs in: to the address it names only. */
export const signInFetch = homeFetch(undefined, sameAddress);

/** A client that isn't signed in yet. A call whose answer names another address fails with SentAway. */
export function signInClient(url: string, check?: () => Promise<string>): Client {
  let away: SentAway | undefined;
  const client = createClient({
    baseUrl: url,
    token: () => null,
    fetch: async (input, init) => {
      try {
        return await signInFetch(input, init);
      } catch (err) {
        if (err instanceof SentAway) away = err;
        throw err;
      }
    },
  });
  // The client gives every request without an answer the same words.
  const call = (async (...args: Parameters<Client["call"]>) => {
    if (check) {
      const now = await check();
      if (now !== url) return signInClient(now).call(...args);
    }
    away = undefined;
    try {
      return await client.call(...args);
    } catch (err) {
      throw away ?? err;
    }
  }) as Client["call"];
  return { ...client, call };
}
