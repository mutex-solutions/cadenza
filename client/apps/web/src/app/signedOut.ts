// Ending a session in this browser: telling the server, and dropping what goes whoever signs in next (the offline shell
// and the account's notifications). App loads it once someone is signed in, so signing out offline has it at hand.
// It takes the transport as types only: a value import would split the transport out of the first bundle's chunk.
import type { ApiError, Client } from "@cadenza/app-transport";
import { ACCOUNT_KEY, joining, keepJoin, keptJoin, OWED_KEY, read, SIGNED_IN, write } from "./kept.ts";
import { dropOldAnswers, SERVERS } from "./unsentWords.ts";

/** True when the server's answer settles nothing: out of reach, failing, or asking to try again later. */
const unheard = (e: unknown) => {
  const status = (e as Partial<ApiError>).status ?? -1;
  return status === 0 || status === 429 || status >= 500;
};

/**
 * Follows what another tab did. Tabs share one session, and each holds things in memory: when another signs out this one
 * does too, when it lets someone else in, or finds another server at an address, this one starts over, and when it signs
 * in, one that waits at sign-in (the only one with a check) follows.
 */
export function changedElsewhere(
  e: StorageEvent,
  sync: { clear(): Promise<void> },
  resetSession: () => Promise<void>,
  check?: () => Promise<void>,
): void {
  // Whoever joins here enters once the codes are put away, and finds then who is signed in.
  if (joining.now) return;
  // The invite link this tab keeps would hold it back.
  if ((e.key === ACCOUNT_KEY || e.key === SIGNED_IN) && e.newValue && e.newValue !== e.oldValue && keptJoin()) keepJoin(null);
  if ((e.key === ACCOUNT_KEY || e.key?.startsWith(SERVERS)) && e.oldValue && e.newValue !== e.oldValue) {
    dropOldAnswers();
    void sync.clear().finally(() => location.reload());
  } else if (e.key === SIGNED_IN && e.newValue) void check?.();
  // A tab the browser had stopped hears late: a sign-in made since is not the one that ended.
  else if (e.key === SIGNED_IN && e.oldValue && !read(SIGNED_IN)) void resetSession();
}

/** over: another server is there, and what a sign-in had at the one before goes too. */
export function dropTraces(over = false): Promise<void> {
  clearPrivateCaches();
  return stopNotifications(over);
}

/** Drops the offline shell from this page, even when the API is on another origin or logout failed. */
function clearPrivateCaches(): void {
  try {
    if ("serviceWorker" in navigator) navigator.serviceWorker?.controller?.postMessage({ type: "clear-private-caches" });
  } catch {
    /* no service worker in this browser */
  }
  try {
    if (typeof caches !== "undefined" && typeof caches.keys === "function") {
      void caches
        .keys()
        .then((keys) => Promise.all(keys.filter((k) => k.startsWith("cadenza-")).map((k) => caches.delete(k))))
        .catch(() => undefined);
    }
  } catch {
    /* Cache Storage unavailable, e.g. an insecure context */
  }
}

/**
 * Takes the account's notifications off the screen and stops new ones here. The server stops them too when it hears of
 * the sign-out; it may not have.
 */
async function stopNotifications(over: boolean): Promise<void> {
  try {
    const reg = await navigator.serviceWorker?.getRegistration?.("/sw.js");
    for (const n of (await reg?.getNotifications?.()) ?? []) n.close();
    await navigator.clearAppBadge?.();
    // This may come late: whoever signed in since keeps theirs.
    if (!over && read(SIGNED_IN)) return;
    // Without permission there is no subscription, and WebKit on Linux never comes back from being asked for one.
    if (typeof Notification !== "undefined" && Notification.permission === "granted")
      await (await reg?.pushManager?.getSubscription())?.unsubscribe();
  } catch {
    /* notifications unavailable */
  }
}

/** Signs out. The server holds the session cookie, so one it couldn't be told about stays owed, for endOwedSession. */
export async function signOut(client: Client): Promise<void> {
  try {
    await client.call("logout");
  } catch (e) {
    if (unheard(e)) return;
  }
  write(OWED_KEY, null);
}

/**
 * Ends the session an earlier sign-out left open, or this browser would still open its account. False while the server
 * can't be reached. A session started since has another CSRF value and is left alone: by this page when it can read the
 * cookie, else by the server, which refuses the value.
 */
export async function endOwedSession(client: Client, cookie: string | undefined): Promise<boolean> {
  const owed = read(OWED_KEY);
  if (owed && (!cookie || owed === cookie)) {
    try {
      await client.call("logout", { session: owed });
    } catch (e) {
      if (unheard(e)) return false;
    }
  }
  // Another sign-out may be owed by now.
  if (read(OWED_KEY) === owed) write(OWED_KEY, null);
  return true;
}

/** How long a page at sign-in waits before it asks a server that was away again: a little longer each time. */
const FIRST_WAIT_MS = 2_000;
const LONGEST_WAIT_MS = 60_000;

/**
 * Tells the server of an owed sign-out as soon as it answers, from a page that stays open; then calls onEnded. Returns how
 * to stop.
 */
export function endOwedLater(end: () => Promise<boolean>, onEnded: () => void): () => void {
  let live = true;
  let asking = false;
  let wait = FIRST_WAIT_MS;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const ask = async () => {
    if (asking || !live) return;
    asking = true;
    clearTimeout(timer);
    const ended = await end().catch(() => false);
    asking = false;
    if (!live) return;
    if (ended) {
      stop();
      return onEnded();
    }
    timer = setTimeout(() => void ask(), wait);
    wait = Math.min(wait * 2, LONGEST_WAIT_MS);
  };
  const now = () => void ask();
  const stop = () => {
    live = false;
    clearTimeout(timer);
    window.removeEventListener("online", now);
    window.removeEventListener("focus", now);
  };
  window.addEventListener("online", now);
  window.addEventListener("focus", now);
  timer = setTimeout(now, wait);
  return stop;
}
