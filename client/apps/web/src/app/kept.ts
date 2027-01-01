// The browser storage behind account.ts: reads and writes that never throw, and the keys more than one file uses.
import type { Output } from "@cadenza/app-transport";

/** Someone is signed in: offline, the saved copy may be shown. Each sign-in has its own value, so tabs can tell them apart. */
export const SIGNED_IN = "cadenza.signedIn";
/** The account the kept things belong to. */
export const ACCOUNT_KEY = "cadenza.account";
/**
 * What tells that person from somebody else at another server: the account, the server it was at (SERVERS), its
 * mode and the confirmed address. For this browser only: never shown or sent.
 */
export const PERSON_KEY = "cadenza.account-person";
/** The server's mode, and the person's address, which is there only once it is confirmed. */
export type Person = Partial<Pick<Output<"me">, "mode" | "email">>;

/** An address as servers compare it. */
export const plainAddress = (email = "") => email.trim().toLowerCase();

/** The session this browser is signed in with, by its CSRF value, where the page can't read the cookie that holds it. */
export const SESSION_KEY = "cadenza.session";
/** Where an emailed link and an invite link open. */
export const LINK_PATH = "/signin/email";
const JOIN_KEY = "cadenza.joinToken";
/** Now while somebody joins in this tab, until the recovery codes, shown only once, are put away: it follows no other tab. */
export const joining = { now: false };
/** The emailed code this tab waits for (EmailForm.tsx). */
export const SENT_KEY = "cadenza.emailCode";

/** The invite link this tab opened there and nobody joined with yet: it outlasts a reload, and no other tab has it. */
export function keptJoin(): string | null {
  try {
    return location.pathname === LINK_PATH ? sessionStorage.getItem(JOIN_KEY) : null;
  } catch {
    return null; // storage blocked: nothing is kept
  }
}

/** Keeps the invite link for this tab and takes it out of the address; null once somebody joined, or follows another tab. */
export function keepJoin(token: string | null): void {
  let kept = false;
  try {
    if (token) sessionStorage.setItem(JOIN_KEY, token);
    else sessionStorage.removeItem(JOIN_KEY);
    kept = !!token;
  } catch {
    /* storage blocked: a reload loses the link */
  }
  history.replaceState(null, "", kept ? LINK_PATH : "/");
}

/** Somebody entered in this tab, whichever way: what it kept for a reload on the way in is over. */
export function forgetWayIn(): void {
  try {
    for (const key of [JOIN_KEY, SENT_KEY]) sessionStorage.removeItem(key);
  } catch {
    /* storage blocked: nothing is kept */
  }
}

/** The session a sign-out could not end because the server was out of reach, by its CSRF value. */
export const OWED_KEY = "cadenza.signout-owed";

/** Before the name of each thing this server said last that it can do (useFeature.ts). */
export const FEATURES = "cadenza.feature/";

/** The drafts saved in this browser lately, on any source: their notes are your own also after a reload (ownWork). */
export const SAVES_KEY = "cadenza.saves";
export const keptSaves = { read: () => read(SAVES_KEY), write: (text: string) => write(SAVES_KEY, text) };

/** The versions of notes whose replaced lines this browser told about (toldHere.ts). */
export const TOLD_KEY = "cadenza.notes.told";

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
