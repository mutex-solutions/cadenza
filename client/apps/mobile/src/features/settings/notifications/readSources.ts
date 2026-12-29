// What each signed-in source's notifications are now: what the phone keeps, and what its server says. Reading only:
// nothing here may change anything at a server.
import type { NotificationEntry, NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import type { SourceConn } from "../../../app/connections";
import type { Shell } from "../../../app/shell";
import { readNotifySettings, withChange } from "../../../lib/notifySettings";
import { registrationRests } from "../../../lib/pushRegistration";
import { devicesOf } from "../../../lib/sourceStore";
import { pushProblem } from "../../../native/notifications";
import type { Trouble } from "./trouble";

export interface NotifySourceState {
  id: string;
  name: string;
  /** The person's choice for this source, also while something stops it. */
  on: boolean;
  trouble?: Trouble;
  /** Reconnected on this page. */
  mended?: boolean;
  deviceId: string | null;
  /** As its server had them when last seen, with what was set here since. */
  settings?: NotificationSettings;
  /** Something set here hasn't reached its server. */
  owed: boolean;
  /** null: the server can't say how it sends; undefined: it hasn't yet. */
  push?: PushConfig | null;
  log: NotificationEntry[];
}

export type Store = Shell["store"];

/** One source as the phone keeps it, before any server answers. */
export async function kept(store: Store, { source }: SourceConn): Promise<NotifySourceState> {
  const { record } = await store.notifyKept(source.id);
  const deviceId = (await store.getDevice(source.id))?.deviceId ?? null;
  const on = record !== null;
  return { id: source.id, name: source.name, on, deviceId, log: [], ...(await keptSettings(store, source.id, on)) };
}

/** The settings of one source, and whether its server still lacks a change of them. */
export async function keptSettings(store: Store, id: string, on: boolean): Promise<Pick<NotifySourceState, "settings" | "owed">> {
  const { seen, owedOn, ...kept } = await store.notifySettings(id);
  // What is off on this phone is not changed from here.
  const owed = on ? kept.owed : undefined;
  // A choice that waits hides what was chosen since: what is pressed over it was made on the same settings as it was.
  return { settings: seen && { ...withChange(seen, owed), ...(owed && owedOn && { shows_rev: owedOn }) }, owed: !!owed };
}

/** Whether the server has this phone. One it lost is registered again as the app starts or comes back, not from here. */
async function connected(store: Store, conn: SourceConn): Promise<boolean> {
  const ids = devicesOf(store, conn.source.id);
  const listed = async () => {
    const mine = (await ids.get())?.deviceId;
    return !!mine && (await conn.client.call("devices")).devices.some((d) => d.id === mine);
  };
  if (await listed()) return true;
  await registrationRests(ids);
  return listed();
}

/**
 * off: Allow notifications is. live: they can arrive as far as this phone is concerned. onAway: its settings can't be
 * read; other answers may still take a while.
 */
export async function readSource(
  store: Store,
  conn: SourceConn,
  { off, live, onAway }: { off: boolean; live: boolean; onAway: () => void },
): Promise<NotifySourceState> {
  const { client } = conn;
  const has = live && (await store.notifyKept(conn.source.id)).record !== null;
  const [there, problem, answered, push, log] = await Promise.all([
    has
      ? connected(store, conn).then(
          (yes) => (yes ? "yes" : "no"),
          () => "unknown",
        )
      : "off",
    pushProblem(client),
    readNotifySettings(store, conn.source.id, client).then(
      () => true,
      () => (onAway(), false),
    ),
    client.call("push-config").catch(() => null),
    client.call("notifications").then(
      (l) => l.items,
      () => [],
    ),
  ]);
  const now = await kept(store, conn);
  const trouble = ((): Trouble | undefined => {
    if (problem === "nopush") return "nopush";
    // A phone the server has gets its pushes, whether or not it reaches the relay itself.
    if (problem === "relay" && there !== "yes") return "relay";
    if (!answered) return "away";
    if (now.on && there === "no") return "disconnected";
    // Not allowed here any more, but the server could not be told.
    return off && now.deviceId ? "unsaved" : undefined;
  })();
  return { ...now, push, log, ...(trouble && { trouble }) };
}
