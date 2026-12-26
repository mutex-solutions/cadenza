// Ending a session in this browser: telling the server, and dropping what goes whoever signs in next (the offline shell
// and the account's notifications). App loads it once someone is signed in, so signing out offline has it at hand.
// It takes the transport as types only: a value import would split the transport out of the first bundle's chunk.
import type { ApiError, Client } from "@cadenza/app-transport";
import { ACCOUNT_KEY, OWED_KEY, read, SIGNED_IN, write } from "./kept.ts";
import { dropOldAnswers } from "./unsentWords.ts";

/** True when the server's answer settles nothing: out of reach, failing, or asking to try again later. */
const unheard = (e: unknown) => {
  const status = (e as Partial<ApiError>).status ?? -1;
  return status === 0 || status === 429 || status >= 500;
};

/**
 * Follows what another tab did. Tabs share one session, and each holds things in memory: when another signs out this one
 * does too, when it lets someone else in, this one starts over, and when it signs in, one that waits at sign-in (the
 * only one with a check) follows.
 */
export function changedElsewhere(
  e: StorageEvent,
  sync: { clear(): Promise<void> },
  resetSession: () => Promise<void>,
  check?: () => Promise<void>,
): void {
  if (e.key === ACCOUNT_KEY && e.oldValue && e.newValue !== e.oldValue) {
    dropOldAnswers();
    void sync.clear().finally(() => location.reload());
  } else if (e.key === SIGNED_IN && e.newValue) void check?.();
  // A tab the browser had stopped hears late: a sign-in made since is not the one that ended.
  else if (e.key === SIGNED_IN && e.oldValue && !read(SIGNED_IN)) void resetSession();
}

export function dropTraces(): Promise<void> {
  clearPrivateCaches();
  return stopNotifications();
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
async function stopNotifications(): Promise<void> {
  try {
    const reg = await navigator.serviceWorker?.getRegistration?.("/sw.js");
    for (const n of (await reg?.getNotifications?.()) ?? []) n.close();
    await navigator.clearAppBadge?.();
    // This may come late: whoever signed in since keeps theirs.
    if (read(SIGNED_IN)) return;
    // Without permission there is no subscription, and WebKit on Linux never comes back from being asked for one.
    if (typeof Notification !== "undefined" && Notification.permission === "granted")
      await (await reg?.pushManager?.getSubscription())?.unsubscribe();
  } catch {
    /* notifications unavailable */
  }
}

/** Signs out. The server holds the session cookie, so one it couldn't be told about is ended by endOwedSession. */
export async function signOut(client: Client, csrf: string | undefined): Promise<void> {
  try {
    await client.call("logout");
  } catch (e) {
    if (unheard(e)) write(OWED_KEY, csrf ?? null);
  }
}

/**
 * Ends the session an earlier sign-out left open, or this browser would still open its account. False while the server
 * can't be reached. A session started since has another CSRF value and is left alone.
 */
export async function endOwedSession(client: Client, csrf: string | undefined): Promise<boolean> {
  const owed = read(OWED_KEY);
  if (owed && owed === csrf) {
    try {
      await client.call("logout");
    } catch (e) {
      if (unheard(e)) return false;
    }
  }
  write(OWED_KEY, null);
  return true;
}
