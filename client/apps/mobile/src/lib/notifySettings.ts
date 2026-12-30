/**
 * The notification settings a person sets once for every server: what this phone last saw at each, and what a server
 * hasn't taken yet. That waits on the phone, also after the app was closed, and goes when the server answers.
 */
import { choosing, notificationTurn, saveNotificationChanges, showsMore, showsNow, withShows, type Shows } from "@cadenza/app-state";
import { ApiError, PlainError, type Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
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

/** The number of what shows, which every choice of it moves on. A server that just got it starts at 1. */
const revOf = (s: NotificationSettings) => s.shows_rev ?? 1;

/** Whether somebody chose what shows since it had this number, also the same again. */
const choseSince = (rev: number, now: NotificationSettings) => !!now.shows_rev && now.shows_rev !== rev;

/** A choice to show more that was made on what a server no longer has: the newer one stays. */
class ChoseSince extends PlainError {}

/** Whether a press to show more came too late, as the reading before it or the server itself said. */
export const cameTooLate = (e: unknown): boolean => e instanceof ChoseSince || (e instanceof ApiError && e.reason === "stale");

/**
 * What a server still has to take, now that it said what it has. What somebody changed there since this phone last saw
 * it stays as they set it, except what was pressed just now. A choice to show more gives way to any choice since the
 * settings it was made on, as the server has it; for one pressed just now, sendNotifySettings sees to that.
 */
function stillOwed(
  { seen, owed, owedOn }: KeptNotify,
  now: NotificationSettings,
  pressed: NotifyChange = {},
): Pick<KeptNotify, "owed" | "owedOn"> {
  if (!owed) return {};
  const left = FIELDS.filter((f) => {
    if (owed[f] === undefined || valueOf(withChange(now, { [f]: owed[f] }), f) === valueOf(now, f)) return false;
    if (!seen || f in pressed) return true;
    if (f === "shows" && owed.shows && showsMore(owed.shows, showsNow(now)) && choseSince(owedOn ?? revOf(seen), now)) return false;
    return valueOf(seen, f) === valueOf(now, f);
  });
  if (!left.length) return {};
  return { owed: Object.fromEntries(left.map((f) => [f, owed[f]])), ...(left.includes("shows") && { owedOn }) };
}

type Store = Pick<SourceStore, "notifyKept" | "notifySettings" | "changeNotifySettings" | "signInOf">;

/** The numbers this phone's own choices took a server through: a second tap may come before the page shows the first. */
const own = new WeakMap<Client, { from: number; to: number }>();

function noteOwn(client: Client, from: number, to: number) {
  const was = own.get(client);
  if (to !== from) own.set(client, { from: was?.to === from ? was.from : from, to });
}

/** The number of the settings a page showed, moved on by this phone's own choices since. */
function pageRev(client: Client, on: NotificationSettings): number {
  const rev = revOf(on);
  const mine = own.get(client);
  return mine && rev >= mine.from && rev < mine.to ? mine.to : rev;
}

/** Whether somebody else chose what shows since the page showed `on`, and `shows` is more than that. */
const tooLate = (client: Client, shows: Shows, on: NotificationSettings, now: NotificationSettings): boolean =>
  showsMore(shows, showsNow(now)) && choseSince(pageRev(client, on), now);

/** What is owed with this change too, which was pressed while the page showed `on`. */
const withPress = (k: KeptNotify, change: NotifyChange, client?: Client, on?: NotificationSettings): KeptNotify => ({
  ...k,
  owed: joined(k.owed, change),
  ...(change.shows && { owedOn: client && on && pageRev(client, on) }),
});

/** Notes what the server has. It changes nothing there. */
export function readNotifySettings(store: Store, id: string, client: Client): Promise<KeptNotify> {
  const signIn = store.signInOf(id);
  return notificationTurn(client, async () => {
    const now = await client.call("notification-settings");
    return store.changeNotifySettings(id, signIn, (k) => ({ seen: now, ...stillOwed(k, now) }), "server");
  });
}

/** Keeps a change for a server; sendNotifySettings brings it there. on: the settings the page showed when it was pressed. */
export const oweNotifySettings = (
  store: Store,
  id: string,
  change: NotifyChange,
  client?: Client,
  on?: NotificationSettings,
): Promise<KeptNotify> => store.changeNotifySettings(id, store.signInOf(id), (k) => withPress(k, change, client, on));

/** Forgets what a server hasn't taken: its notifications are off on this phone, so it is left as it is. */
export const dropOwed = (store: Store, id: string, signIn = store.signInOf(id)): Promise<KeptNotify> =>
  store.changeNotifySettings(id, signIn, ({ seen }) => ({ seen }));

/**
 * Brings a server what it hasn't taken. Rejects when it couldn't: that goes on waiting, except a choice to show more that
 * came too late. pressed: chosen just now; on: the settings the page showed then.
 */
export function sendNotifySettings(
  store: Store,
  id: string,
  client: Client,
  pressed?: NotifyChange,
  on?: NotificationSettings,
): Promise<void> {
  const signIn = store.signInOf(id);
  let fields: string[] = [];
  const sending = notificationTurn(client, async () => {
    if (!pressed && !(await store.notifySettings(id)).owed) return;
    if ((await store.notifyKept(id)).record === null) return void (await dropOwed(store, id, signIn));
    let after: NotificationSettings | undefined;
    const now = await client.call("notification-settings");
    const late = !!pressed?.shows && !!on && tooLate(client, pressed.shows, on, now);
    const { owed } = await store.changeNotifySettings(
      id,
      signIn,
      (k) => {
        // A reading that began before the press may have taken it for older than what somebody changed there.
        const all = pressed ? withPress(k, pressed, client, on) : k;
        return { seen: now, ...stillOwed(late ? { ...all, owed: { ...all.owed, shows: undefined } } : all, now, pressed) };
      },
      "server",
    );
    fields = Object.keys({ ...owed, ...pressed });
    const shows = late ? undefined : pressed?.shows;
    try {
      if (owed || (shows && now.shows_rev)) after = await save(store, { id, signIn, client }, now, owed, shows);
    } catch (e) {
      // The rest waits and is shown so; that the choice came too late is said only here.
      if (!late) throw e;
    }
    if (late) throw new ChoseSince(S.notifications.choseSince);
    return after;
  });
  return choosing(
    client,
    sending,
    () => store.signInOf(id) === signIn,
    () => fields,
  ).then(() => undefined);
}

/** Sends what is owed on top of now, and notes what the server has then. */
async function save(
  store: Store,
  { id, signIn, client }: { id: string; signIn: number; client: Client },
  now: NotificationSettings,
  owed?: NotifyChange,
  shows?: Shows,
): Promise<NotificationSettings> {
  try {
    const after = await saveNotificationChanges(client, now, withChange(now, owed), shows);
    // One choice moves the number on by one. Further on, or without a choice sent, somebody else chose meanwhile.
    const mine = (shows ?? owed?.shows) && after.shows_rev === (now.shows_rev ?? 0) + 1 ? now.shows_rev : undefined;
    if (mine) noteOwn(client, mine, mine + 1);
    // What was pressed meanwhile is still to go, and this phone's own choice is no reason to hold it back.
    const next = (k: KeptNotify) => (mine && k.owedOn === mine ? { ...k, owedOn: mine + 1 } : k);
    await store.changeNotifySettings(id, signIn, (k) => ({ seen: after, ...stillOwed({ ...next(k), seen: undefined }, after) }), "server");
    return after;
  } catch (e) {
    // Somebody chose between the reading and this: the choice to show more waits no longer, the rest does.
    if (cameTooLate(e)) {
      const { notifications: newest = now } = e as ApiError;
      const rest = ({ owed: o }: KeptNotify) => (o?.shows && showsMore(o.shows, showsNow(newest)) ? { ...o, shows: undefined } : o);
      await store.changeNotifySettings(
        id,
        signIn,
        (k) => ({ seen: newest, ...stillOwed({ ...k, seen: undefined, owed: rest(k) }, newest) }),
        "server",
      );
    }
    throw e;
  }
}
