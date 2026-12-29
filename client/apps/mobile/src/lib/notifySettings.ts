/**
 * The notification settings a person sets once for every server: what this phone last saw at each, and what a server
 * hasn't taken yet. That waits on the phone, also after the app was closed, and goes when the server answers.
 */
import { saveNotificationChanges, showsMore, showsNow, withShows } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import type { KeptNotify, NotifyChange } from "./keptNotify";
import type { SourceStore } from "./sourceStore";

type Field = keyof NotifyChange;
const FIELDS = ["question", "review", "request", "publish", "shows", "quiet"] as const satisfies readonly Field[];

export function withChange(s: NotificationSettings, { shows, quiet, ...kinds }: NotifyChange = {}): NotificationSettings {
  const out = { ...s, ...kinds, quiet: { ...s.quiet, ...quiet } };
  return shows ? withShows(out, shows) : out;
}

const joined = (a: NotifyChange = {}, b: NotifyChange): NotifyChange => ({
  ...a,
  ...b,
  ...((a.quiet || b.quiet) && { quiet: { ...a.quiet, ...b.quiet } }),
});

function valueOf(s: NotificationSettings, f: Field): unknown {
  if (f === "shows") return showsNow(s);
  return f === "quiet" ? [s.quiet.on, s.quiet.start, s.quiet.end, s.quiet.tz].join() : s[f];
}

/**
 * Whether somebody chose what shows since this phone last saw it, also the same again. The number says so; a server that
 * just got it starts at 1.
 */
const choseSince = (seen: NotificationSettings, now: NotificationSettings) => !!now.shows_rev && now.shows_rev !== (seen.shows_rev ?? 1);

/**
 * What a server still has to take, now that it said what it has. What somebody changed there since this phone last saw
 * it stays as they set it, except what was pressed just now. A choice to show more gives way to any choice since, as the
 * server has it.
 */
function stillOwed({ seen, owed }: KeptNotify, now: NotificationSettings, pressed: NotifyChange = {}): NotifyChange | undefined {
  if (!owed) return undefined;
  const left = FIELDS.filter((f) => {
    if (owed[f] === undefined || valueOf(withChange(now, { [f]: owed[f] }), f) === valueOf(now, f)) return false;
    if (!seen || f in pressed) return true;
    if (f === "shows" && owed.shows && showsMore(owed.shows, showsNow(now)) && choseSince(seen, now)) return false;
    return valueOf(seen, f) === valueOf(now, f);
  });
  return left.length ? Object.fromEntries(left.map((f) => [f, owed[f]])) : undefined;
}

type Store = Pick<SourceStore, "notifyKept" | "notifySettings" | "changeNotifySettings" | "signInOf">;

/** Reading and sending take turns at each server, so no old answer counts as somebody's change. */
const turns = new WeakMap<Client, Promise<unknown>>();

function inTurn<T>(client: Client, work: () => Promise<T>): Promise<T> {
  const done = (turns.get(client) ?? Promise.resolve()).then(work, work);
  turns.set(client, done);
  return done;
}

/** Notes what the server has. It changes nothing there. */
export function readNotifySettings(store: Store, id: string, client: Client): Promise<KeptNotify> {
  const signIn = store.signInOf(id);
  return inTurn(client, async () => {
    const now = await client.call("notification-settings");
    return store.changeNotifySettings(id, signIn, (k) => ({ seen: now, owed: stillOwed(k, now) }), "server");
  });
}

/** Keeps a change for a server; sendNotifySettings brings it there. */
export const oweNotifySettings = (store: Store, id: string, change: NotifyChange): Promise<KeptNotify> =>
  store.changeNotifySettings(id, store.signInOf(id), (k) => ({ ...k, owed: joined(k.owed, change) }));

/** Forgets what a server hasn't taken: its notifications are off on this phone, so it is left as it is. */
export const dropOwed = (store: Store, id: string, signIn = store.signInOf(id)): Promise<KeptNotify> =>
  store.changeNotifySettings(id, signIn, ({ seen }) => ({ seen }));

/** Brings a server what it hasn't taken. Rejects when it couldn't: that goes on waiting. pressed: chosen just now. */
export function sendNotifySettings(store: Store, id: string, client: Client, pressed?: NotifyChange): Promise<void> {
  const signIn = store.signInOf(id);
  return inTurn(client, async () => {
    if (!pressed && !(await store.notifySettings(id)).owed) return;
    if ((await store.notifyKept(id)).record === null) return void (await dropOwed(store, id, signIn));
    const now = await client.call("notification-settings");
    const { owed } = await store.changeNotifySettings(
      id,
      signIn,
      (k) => {
        // A reading that began before the press may have taken it for older than what somebody changed there.
        const all = pressed ? { ...k, owed: joined(k.owed, pressed) } : k;
        return { seen: now, owed: stillOwed(all, now, pressed) };
      },
      "server",
    );
    if (!owed && !(pressed?.shows && now.shows_rev)) return;
    const after = await saveNotificationChanges(client, now, withChange(now, owed), pressed?.shows);
    // What was pressed meanwhile is still to go.
    await store.changeNotifySettings(id, signIn, (k) => ({ seen: after, owed: stillOwed({ ...k, seen: undefined }, after) }), "server");
  });
}
