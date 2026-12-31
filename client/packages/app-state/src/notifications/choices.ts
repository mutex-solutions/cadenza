/**
 * The notification choices made in this app, by the client of their server. The server keeps them, so settings sync hears
 * here that there is a new one, and waits for one that is still on its way instead of saving an older choice over it.
 */
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";

/** bySync: settings sync saved it, and nobody chose it here. */
type Hears = (saved: NotificationSettings, bySync: boolean, fields?: string[]) => void;

interface Choices {
  pending?: boolean;
  made: number;
  turn?: Promise<unknown>;
  /** Ends when no choice is on its way. */
  underWay: Promise<unknown>;
  heard: Set<Hears>;
}

const all = new WeakMap<object, Choices>();

function of(client: object): Choices {
  const c = all.get(client) ?? { made: 0, underWay: Promise.resolve(), heard: new Set<Hears>() };
  all.set(client, c);
  return c;
}

/** A sync write and a read followed by an edit must take turns, including on older servers that replace every field. */
export function notificationTurn<T>(client: Client, work: () => Promise<T>): Promise<T> {
  const c = of(client);
  const done = (c.turn ?? Promise.resolve()).then(work, work);
  c.turn = done;
  return done;
}

export function unchanged(client: Client) {
  const c = of(client),
    made = c.made;
  return () => c.made === made;
}

/** Only the newest choice needs an answer before sync starts. */
export function notificationsWait(client: Client): boolean {
  return !!of(client).pending;
}

/** Says that the server has other settings now. */
export function settingsSaved(client: Client, saved: NotificationSettings, bySync: boolean): void {
  of(client).heard.forEach((f) => f(saved, bySync));
}

/** Marks a choice as on its way until saving ends; what the server has then is told. Returns saving. */
export function choosing<T extends NotificationSettings | void>(
  client: Client,
  saving: Promise<T>,
  current: () => boolean = () => true,
  fields?: () => string[],
): Promise<T> {
  const c = of(client);
  const made = ++c.made;
  c.pending = true;
  const finish = () => {
    if (made === c.made) c.pending = false;
  };
  const listeners = [...c.heard];
  const ended = saving.then((saved) => {
    finish();
    if (!saved || made !== c.made || !current()) return;
    for (const f of listeners) if (c.heard.has(f)) f(saved, false, fields?.());
  }, finish);
  c.underWay = Promise.all([c.underWay, ended]);
  return saving;
}

/** Calls f with what the server has after each change made in this app. Returns how to stop. */
export function onSettingsSaved(client: Client, f: Hears): () => void {
  const { heard } = of(client);
  heard.add(f);
  return () => void heard.delete(f);
}

/** What the server has once every choice made here has reached it. */
export async function settledSettings(client: Client): Promise<NotificationSettings> {
  const c = of(client);
  for (;;) {
    const { made } = c;
    await c.underWay;
    const now = await client.call("notification-settings");
    if (c.made === made) return now;
  }
}
