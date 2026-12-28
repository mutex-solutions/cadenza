// What the presses on the Notifications page do at one source. What a server didn't take is kept for Retry.
import { changeNotificationSettings } from "@cadenza/app-state";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import type { SourceConn } from "../../../app/connections";
import { NotAllowed } from "../../../lib/notifyAsk";
import { missingPushSetup } from "../../../lib/push";
import { devicesOf } from "../../../lib/sourceStore";
import { disableNotifications, enableNotifications, ensureNotifications, pushProblem } from "../../../native/notifications";
import type { NotifySourceState, Store } from "./readSources";

export type Change = (now: NotificationSettings) => NotificationSettings;

/** What each source didn't take, by its id. */
export type Failed = Map<string, { on?: boolean; change?: Change }>;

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
    if (!problem) failed.set(id, { ...failed.get(id), on: true });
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
    at.failed.delete(id);
  } catch {
    at.failed.set(id, { ...at.failed.get(id), on: false });
  }
}

/** Allow notifications, for every source at once. was: what it said before. */
export async function allowAll(at: Desk, signedIn: readonly SourceConn[], on: boolean, was: boolean): Promise<void> {
  const { store } = at;
  const single = signedIn.length === 1;
  await store.setNotificationsOff(!on);
  const wanting = await Promise.all(signedIn.map(async (c) => (await store.notifyKept(c.source.id)).record !== null));
  // With one source its switch is the phone's: on is the person's yes to that source too.
  const chosen = signedIn.filter((_, i) => wanting[i] || (single && on));
  if (!on) {
    await Promise.all(chosen.map((c) => ensureNotifications(c.client, devicesOf(store, c.source.id)).catch(() => undefined)));
    return;
  }
  const [first, ...rest] = chosen;
  if (!first) return;
  try {
    // One asks the system, the others find it allowed.
    const ok = await connect(at, first);
    if (!ok && single && !wanting[0] && !was) await store.setNotificationsOff(true);
    await Promise.all(rest.map((c) => connect(at, c)));
  } catch (e) {
    if (!was) await store.setNotificationsOff(true);
    throw e;
  }
}

/** Saves a change of the settings, with the one that this source didn't take before. */
export async function saveOne({ failed, patch }: Desk, conn: SourceConn, change: Change): Promise<void> {
  const { id } = conn.source;
  const { change: owed, ...left } = failed.get(id) ?? {};
  const both: Change = owed ? (now) => change(owed(now)) : change;
  try {
    const { after } = await changeNotificationSettings(conn.client, both);
    if (left.on === undefined) failed.delete(id);
    else failed.set(id, left);
    patch(id, { settings: after });
  } catch {
    failed.set(id, { ...left, change: both });
    patch(id, { mended: false });
  }
}

/** The one remedy of a source's trouble. allowed: Allow notifications is on. */
export async function mendOne(at: Desk, conn: SourceConn, now: NotifySourceState, allowed: boolean): Promise<void> {
  const { id } = conn.source;
  const owed = at.failed.get(id);
  if (owed?.change) await saveOne(at, conn, (s) => s);
  if (owed?.on !== undefined) await turnOne(at, conn, owed.on);
  // Away: the reading that follows is the retry.
  if (!owed && allowed && now.on && now.trouble !== "away" && (await connect(at, conn))) at.patch(id, { mended: true });
}
