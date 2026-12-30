/** Settings → Notifications: which kinds notify and quiet hours, and the words the apps show for them. */
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings, NotificationSettingsChange } from "@cadenza/app-transport/api";
import { askServerHas } from "../serverFeatures.ts";
import { choosing, notificationTurn } from "./choices.ts";
import { SHOWS_TOAST, showsNow, type Shows } from "./shows.ts";

/** The switches for kinds of notification, in the order Settings shows them. what: under the words "When an agent". */
export const KIND_SWITCHES = [
  { key: "question", what: "asks a question", label: "When an agent asks a question" },
  {
    key: "review",
    what: "posts or needs your OK",
    label: "When an agent posts or needs your OK",
    note: "Also when an agent posts work for you to look at, or changes your note.",
  },
  {
    key: "request",
    what: "wants access",
    label: "When an agent wants access",
    note: "The notification opens the request. It never approves it.",
  },
  { key: "publish", what: "publishes a page", label: "When an agent publishes a page" },
] as const satisfies readonly { key: keyof NotificationSettings; what: string; label: string; note?: string }[];

/**
 * What the server answers before anything is saved: every kind, who and where shown, quiet hours off.
 * @internal Exported for its tests.
 */
export const DEFAULT_NOTIFICATION_SETTINGS: NotificationSettings = {
  question: true,
  review: true,
  request: true,
  publish: true,
  shows: "who",
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

/** The line under the Quiet hours switch. */
export function quietLine(s: NotificationSettings): string {
  return s.quiet.on ? `${s.quiet.start} to ${s.quiet.end}. You get one summary when they end.` : "Off";
}

/** The fields of to that differ from from; undefined when none does. */
function changed<T extends object>(from: T, to: T): Partial<T> | undefined {
  const keys = (Object.keys(to) as (keyof T)[]).filter((k) => to[k] !== from[k]);
  return keys.length ? (Object.fromEntries(keys.map((k) => [k, to[k]])) as Partial<T>) : undefined;
}

/**
 * Saves only what differs between before and after, so nothing another device changes at the same moment is undone.
 * An older server takes only all the settings at once. When the server can't say which it is, nothing is saved.
 * A choice of what shows goes with its number, so the server refuses to show more when somebody chose since. pressed: the
 * person chose that just now; it goes also when the server has it, and an older request to show more is then too late.
 */
export async function saveNotificationChanges(
  client: Client,
  before: NotificationSettings,
  after: NotificationSettings,
  pressed?: Shows,
): Promise<NotificationSettings> {
  const quiet = changed(before.quiet, after.quiet);
  const body: NotificationSettingsChange = { ...changed(before, { ...after, quiet: before.quiet }), ...(quiet && { quiet }) };
  if (pressed && before.shows_rev) body.shows = pressed;
  if (body.shows && before.shows_rev) body.shows_rev = before.shows_rev;
  if (!Object.keys(body).length) return before;
  // One that numbers the choice takes one setting alone, and would ignore the number among all the settings.
  if (before.shows_rev || (await askServerHas(client, "one-setting"))) return client.call("notification-settings-change", { body });
  return client.call("notification-settings-set", { body: after });
}

/** Makes one change on top of what the server holds now, not of what this screen last read. */
export async function changeNotificationSettings(
  client: Client,
  change: (now: NotificationSettings) => NotificationSettings,
): Promise<{ before: NotificationSettings; after: NotificationSettings }> {
  let before!: NotificationSettings;
  let fields: string[] = [];
  const saving = notificationTurn(client, async () => {
    before = await client.call("notification-settings");
    const next = change(before);
    fields = Object.keys(changed(before, next) ?? {});
    return saveNotificationChanges(client, before, next);
  });
  const after = await choosing(client, saving, undefined, () => fields);
  return { before, after };
}

/** Turns quiet hours on or off; turning them on uses this device's time zone, so they follow the owner. */
export function withQuietHours(s: NotificationSettings, on: boolean, timeZone: string): NotificationSettings {
  return { ...s, quiet: { ...s.quiet, on, tz: on && timeZone ? timeZone : s.quiet.tz } };
}

/** Quiet times typed but not saved yet; one nobody touched is left out, so saving never sends it. */
export type TypedTimes = Partial<Pick<NotificationSettings["quiet"], "start" | "end">>;

/** What is still typed but unsaved, given what the server holds now: nothing once it has it or quiet hours are off. */
export function timesLeft(typed: TypedTimes | null, { quiet }: NotificationSettings): TypedTimes | null {
  const saved = (typed?.start ?? quiet.start) === quiet.start && (typed?.end ?? quiet.end) === quiet.end;
  return quiet.on && !saved ? typed : null;
}

export function quietTimeError(start: string, end: string): string {
  const time = /^([01]\d|2[0-3]):[0-5]\d$/;
  if (!time.test(start) || !time.test(end)) return "Use 24-hour time, like 22:00";
  return start === end ? "Choose two different times" : "";
}

/** The toast after a setting changes. */
export function settingsToast(before: NotificationSettings, after: NotificationSettings): string {
  if (showsNow(before) !== showsNow(after)) return SHOWS_TOAST[showsNow(after)];
  if (before.quiet.on !== after.quiet.on)
    return after.quiet.on ? `Quiet hours on: ${after.quiet.start} to ${after.quiet.end}` : "Quiet hours off";
  return "Saved";
}
