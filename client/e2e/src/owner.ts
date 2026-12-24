import { createClient, type Client } from "@cadenza/app-transport";

const ownerPassword = "e2e owner password, not a secret";

/** The web session cookie the server reads (httpapi.CookieName). */
export const sessionCookie = "cadenza_session";

/** The owner, signed in through the real API, as the web app is. */
export interface Owner {
  readonly client: Client;
  /** The web session token; the browser gets it as the session cookie. */
  readonly token: string;
}

// Signs in as a browser does, so the owner's uploads group under its name ("Chrome on macOS").
const asBrowser: typeof fetch = (input, init) => {
  const headers = new Headers(init?.headers);
  headers.set(
    "User-Agent",
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36",
  );
  return fetch(input, { ...init, headers });
};

/**
 * Signs the owner in: sets the password on a new server (first run), or logs
 * in. Uses the same typed client as the web app (@cadenza/app-transport).
 * log is what the server printed: a Public server asks for the setup token in it.
 */
export async function signInOwner(url: string, log = ""): Promise<Owner> {
  const anon = createClient({ baseUrl: url, fetch: asBrowser });
  const version = await anon.call("version");
  const body = { password: ownerPassword };
  const setup_token = version.setup_token_needed ? /cz_setup_[\w-]+/.exec(log)?.[0] : undefined;
  const { token } = version.setup_needed
    ? await anon.call("setup", { body: { ...body, setup_token } })
    : await anon.call("login", { body });
  // No token means the owner has a passkey too (second_factor); the e2e owner never does.
  if (!token) throw new Error("the owner's password sign-in needs a passkey too");
  return { token, client: createClient({ baseUrl: url, token: () => token }) };
}
