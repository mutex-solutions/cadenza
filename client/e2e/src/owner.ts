import { createClient, type Client } from "@cadenza/app-transport";

/** The owner's password on every test server. */
const ownerPassword = "e2e owner password, not a secret";

/** The web session cookie the server reads (httpapi.CookieName). */
export const sessionCookie = "cadenza_session";

/** The owner, signed in through the real API, as the web app is. */
export interface Owner {
  readonly client: Client;
  /** The web session token; the browser gets it as the session cookie. */
  readonly token: string;
}

/**
 * Signs the owner in: sets the password on a new server (first run), or logs
 * in. Uses the same typed client as the web app (@cadenza/app-transport).
 */
export async function signInOwner(url: string): Promise<Owner> {
  const anon = createClient({ baseUrl: url });
  const version = await anon.call("version");
  const body = { password: ownerPassword };
  const { token } = version.setup_needed ? await anon.call("setup", { body }) : await anon.call("login", { body });
  // No token means the owner has a passkey too (second_factor); the e2e owner never does.
  if (!token) throw new Error("the owner's password sign-in needs a passkey too");
  return { token, client: createClient({ baseUrl: url, token: () => token }) };
}
