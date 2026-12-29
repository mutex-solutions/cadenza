// What the presses on the Notifications page do at the sources. What a server didn't take is kept for Retry.
import type { NotificationSettings } from "@cadenza/app-transport/api";
import type { SourceConn } from "../../../app/connections";
import { NotAllowed } from "../../../lib/notifyAsk";
import type { NotifyChange } from "../../../lib/keptNotify";
import { cameTooLate, dropOwed, oweNotifySettings, sendNotifySettings } from "../../../lib/notifySettings";
import { missingPushSetup } from "../../../lib/push";
import { devicesOf } from "../../../lib/sourceStore";
import { askPermission, disableNotifications, enableNotifications, ensureNotifications, pushProblem } from "../../../native/notifications";
import type { NotifySourceState, Store } from "./readSources";

/** The sources, by id, that couldn't be turned on or off. */
export type Failed = Map<string, boolean>;

/** Where a press works. patch shows what became of one source. */
export interface Desk {
  store: Store;
  failed: Failed;
  patch: (id: string, next: Partial<NotifySourceState>) => void;
}

/** Turns one source on, or says what went wrong under it. */
async function connect({ store, failed, patch }: Desk, conn: SourceConn): Promise<boolean> {
  const { id } = conn.source;
  try {
    await enableNotifications(conn.client, devicesOf(store, id));
    failed.delete(id);
    patch(id, { trouble: undefined });
    return true;
  } catch (e) {
    if (missingPushSetup(e) || e instanceof NotAllowed) throw e;
    const problem = await pushProblem(conn.client).catch(() => null);
    if (!problem) failed.set(id, true);
    patch(id, { trouble: problem ?? "unsaved", mended: false });
    return false;
  }
}

export async function turnOne(at: Desk, conn: SourceConn, on: boolean): Promise<void> {
  if (on) return void (await connect(at, conn));
  const { id } = conn.source;
  const ids = devicesOf(at.store, id);
  try {
    await disableNotifications(conn.client, ids);
    // One that was on before its sign-in ended has nothing at the server to remove.
    await ids.clear();
    await dropOwed(at.store, id);
    at.failed.delete(id);
  } catch {
    at.failed.set(id, false);
  }
}

/** Tells these servers to stop while Allow notifications is off. Each source keeps its own choice. */
const stopAll = (store: Store, conns: readonly SourceConn[]) =>
  Promise.all(conns.map((c) => ensureNotifications(c.client, devicesOf(store, c.source.id)).catch(() => undefined)));

/** Allow notifications, for every source at once. was: what it said before. */
export async function allowAll(at: Desk, signedIn: readonly SourceConn[], on: boolean, was: boolean): Promise<void> {
  const { store } = at;
  const single = signedIn.length === 1;
  await store.setNotificationsOff(!on);
  const wanting = await Promise.all(signedIn.map(async (c) => (await store.notifyKept(c.source.id)).record !== null));
  // With one source its switch is the phone's: on is the person's yes to that source too.
  const chosen = signedIn.filter((_, i) => wanting[i] || (single && on));
  if (!on) {
    await stopAll(store, chosen);
    return;
  }
  const [first, ...rest] = chosen;
  let others: Promise<boolean>[] = [];
  try {
    // No server is chosen yet: the system is asked all the same, or each server's own switch would rest for good.
    if (!first) return await askPermission();
    // One asks the system, the others find it allowed.
    const ok = await connect(at, first);
    if (!ok && single && !wanting[0] && !was) await store.setNotificationsOff(true);
    others = rest.map((c) => connect(at, c));
    await Promise.all(others);
  } catch (e) {
    if (!was) {
      await store.setNotificationsOff(true);
      // Off again, so no server keeps this phone: also none that was still taking it.
      await Promise.allSettled(others);
      await stopAll(store, chosen);
    }
    throw e;
  }
}

/**
 * Changes the settings of these sources. What a server doesn't take waits on the phone for it. shown: what the page showed
 * of each. Says whether a choice to show more came too late somewhere: the newer one there stays.
 */
export async function changeAll(
  { store }: Desk,
  conns: readonly SourceConn[],
  change: NotifyChange,
  shown: ReadonlyMap<string, NotificationSettings | undefined>,
): Promise<boolean> {
  // Written down first, so closing the app loses nothing.
  await Promise.all(conns.map(({ source: { id }, client }) => oweNotifySettings(store, id, change, client, shown.get(id))));
  const late = await Promise.all(
    conns.map(({ source: { id }, client }) => sendNotifySettings(store, id, client, change, shown.get(id)).then(() => false, cameTooLate)),
  );
  return late.includes(true);
}

/** The one remedy of a source's trouble. allowed: Allow notifications is on. */
export async function mendOne(at: Desk, conn: SourceConn, now: NotifySourceState, allowed: boolean): Promise<void> {
  const { id } = conn.source;
  const owed = at.failed.get(id);
  if (now.owed) await sendNotifySettings(at.store, id, conn.client).catch(() => undefined);
  if (owed !== undefined) return turnOne(at, conn, owed);
  // Notifications are off on this phone, and the server doesn't know it yet.
  if (!allowed && now.deviceId) await ensureNotifications(conn.client, devicesOf(at.store, id)).catch(() => undefined);
  // Away: the reading that follows is the retry.
  if (!now.owed && allowed && now.on && now.trouble !== "away" && (await connect(at, conn))) at.patch(id, { mended: true });
}
