// What each signed-in source's notifications are now: what the phone keeps, and what its server says.
import { changeNotificationSettings } from "@cadenza/app-state";
import type { NotificationEntry, NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import type { SourceConn } from "../../../app/connections";
import type { Shell } from "../../../app/shell";
import { oneQuiet, sameQuiet } from "../../../lib/oneForAll";
import { devicesOf } from "../../../lib/sourceStore";
import { ensureNotifications, pushProblem } from "../../../native/notifications";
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
  settings?: NotificationSettings;
  /** null: the server can't say how it sends; undefined: it hasn't yet. */
  push?: PushConfig | null;
  log: NotificationEntry[];
}

export type Store = Shell["store"];

export const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

/** One source as the phone keeps it, before any server answers. */
export async function kept(store: Store, { source }: SourceConn): Promise<NotifySourceState> {
  const { record } = await store.notifyKept(source.id);
  const deviceId = (await store.getDevice(source.id))?.deviceId ?? null;
  return { id: source.id, name: source.name, on: record !== null, deviceId, log: [] };
}

/** Whether the server has this phone, registering it again where that is due. */
async function connected(store: Store, conn: SourceConn): Promise<boolean> {
  const ids = devicesOf(store, conn.source.id);
  const listed = async () => {
    const mine = (await ids.get())?.deviceId;
    return !!mine && (await conn.client.call("devices")).devices.some((d) => d.id === mine);
  };
  if (await listed()) return true;
  // Lost by the server, or its sign-in ended: registered again, or forgotten when it was removed elsewhere.
  await ensureNotifications(conn.client, ids).catch(() => undefined);
  return listed();
}

/** off: Allow notifications is. live: they can arrive as far as this phone is concerned. */
export async function readSource(store: Store, conn: SourceConn, off: boolean, live: boolean): Promise<NotifySourceState> {
  const { client } = conn;
  // A server that could not be told to stop is told again.
  if (off) await ensureNotifications(client, devicesOf(store, conn.source.id)).catch(() => undefined);
  const has = live && (await store.notifyKept(conn.source.id)).record !== null;
  const [there, problem, settings, push, log] = await Promise.all([
    has
      ? connected(store, conn).then(
          (yes) => (yes ? "yes" : "no"),
          () => "unknown",
        )
      : "off",
    pushProblem(client),
    client.call("notification-settings").catch(() => undefined),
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
    if (!settings) return "away";
    if (now.on && there === "no") return "disconnected";
    // Not allowed here any more, but the server could not be told.
    return off && now.deviceId ? "unsaved" : undefined;
  })();
  return { ...now, settings, push, log, ...(trouble && { trouble }) };
}

/** Gives every source the one set of quiet hours, where theirs differ. Nobody is woken by that: see oneQuiet. */
export async function alignQuiet(list: NotifySourceState[], conns: readonly SourceConn[]): Promise<NotifySourceState[]> {
  const [first, ...rest] = list.flatMap((s) => (s.settings ? [s.settings.quiet] : []));
  if (!first) return list;
  const one = oneQuiet([first, ...rest], zone());
  return Promise.all(
    list.map(async (s) => {
      const conn = conns.find((c) => c.source.id === s.id);
      if (!conn || !s.settings || sameQuiet(s.settings.quiet, one)) return s;
      return changeNotificationSettings(conn.client, (now) => ({ ...now, quiet: one })).then(
        ({ after }) => ({ ...s, settings: after }),
        () => ({ ...s, trouble: "unsaved" as const }),
      );
    }),
  );
}
