// The browser storage behind account.ts: reads and writes that never throw, and the keys more than one file uses.

/** Someone is signed in: offline, the saved copy may be shown. Each sign-in has its own value, so tabs can tell them apart. */
export const SIGNED_IN = "cadenza.signedIn";
/** The account the kept things belong to. */
export const ACCOUNT_KEY = "cadenza.account";
/** The session a sign-out could not end because the server was out of reach, by its CSRF value. */
export const OWED_KEY = "cadenza.signout-owed";

/** Who came in last in this page: known also when the browser keeps nothing, or its storage was cleared. */
export const cameIn = new WeakMap<object, string>();

export function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null; // storage blocked: nothing is kept
  }
}

export function write(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    /* storage blocked: nothing is kept */
  }
}

/** Whose things this page keeps now. */
export const accountOf = (client: object) => read(ACCOUNT_KEY) ?? cameIn.get(client) ?? "";
