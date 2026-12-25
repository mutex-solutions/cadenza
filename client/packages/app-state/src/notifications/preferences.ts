/** Settings → Notifications: kinds, private titles and quiet hours, and the words the apps show for them. */
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings, NotificationSettingsChange, PushConfig } from "@cadenza/app-transport/api";
import { askServerHas } from "../serverFeatures.ts";
import { titleCarriers } from "./relay.ts";

/** The switches for kinds of notification, in the order Settings shows them. */
export const KIND_SWITCHES = [
  { key: "question", label: "When an agent asks a question" },
  {
    key: "review",
    label: "When an agent wants your OK",
    note: "Also when an agent posts work for you to look at, or changes your canvas.",
  },
  {
    key: "request",
    label: "When an agent wants to read, edit or publish something of yours",
    note: "The notification opens the request. It never approves it.",
  },
  { key: "publish", label: "When an agent publishes something" },
] as const satisfies readonly { key: keyof NotificationSettings; label: string; note?: string }[];

/**
 * What the server answers before anything is saved: every kind, private titles on, quiet hours off.
 * @internal Exported for its tests.
 */
export const DEFAULT_NOTIFICATION_SETTINGS: NotificationSettings = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

/** The line under the Quiet hours switch. */
export function quietLine(s: NotificationSettings): string {
  return s.quiet.on ? `${s.quiet.start} to ${s.quiet.end}. You get one summary when they end.` : "Off";
}

/**
 * The line under the Private titles switch: what shows, and who carries the titles once it is off. push is undefined
 * until the server says how it sends, and null when it can't.
 */
export function privateTitlesLine(s: NotificationSettings, push: PushConfig | null | undefined): string {
  const carriers = titleCarriers(push);
  if (s.private_titles)
    return (
      "Lock screens show “An agent asks a question”, never what it wrote." +
      (carriers && ` If you turn this off, titles pass through ${carriers}.`)
    );
  return "Titles show on the lock screen: the agent's short title, never its work." + (carriers && ` They pass through ${carriers}.`);
}

/** Whether the Private titles switch must wait: nobody turns it off before the app can say who carries the titles then. */
export function privateTitlesWait(s: NotificationSettings, push: PushConfig | null | undefined): boolean {
  return s.private_titles && push === undefined;
}

/** The fields of to that differ from from; undefined when none does. */
function changed<T extends object>(from: T, to: T): Partial<T> | undefined {
  const keys = (Object.keys(to) as (keyof T)[]).filter((k) => to[k] !== from[k]);
  return keys.length ? (Object.fromEntries(keys.map((k) => [k, to[k]])) as Partial<T>) : undefined;
}

/**
 * Saves only what differs between before and after, so nothing another device changes at the same moment is undone.
 * An older server takes only all the settings at once. When the server can't say which it is, nothing is saved.
 */
export async function saveNotificationChanges(
  client: Client,
  before: NotificationSettings,
  after: NotificationSettings,
): Promise<NotificationSettings> {
  const quiet = changed(before.quiet, after.quiet);
  const body: NotificationSettingsChange = { ...changed(before, { ...after, quiet: before.quiet }), ...(quiet && { quiet }) };
  if (!Object.keys(body).length) return before;
  if (await askServerHas(client, "one-setting")) return client.call("notification-settings-change", { body });
  return client.call("notification-settings-set", { body: after });
}

/** Makes one change on top of what the server holds now, not of what this screen last read. */
export async function changeNotificationSettings(
  client: Client,
  change: (now: NotificationSettings) => NotificationSettings,
): Promise<{ before: NotificationSettings; after: NotificationSettings }> {
  const before = await client.call("notification-settings");
  return { before, after: await saveNotificationChanges(client, before, change(before)) };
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
  if (!time.test(start) || !time.test(end)) return "Enter both times in 24-hour format, like 22:00.";
  return start === end ? "Choose different start and end times." : "";
}

/** The toast after a switch changes. */
export function settingsToast(before: NotificationSettings, after: NotificationSettings): string {
  if (before.private_titles !== after.private_titles) return after.private_titles ? "Private titles on" : "Titles show on the lock screen";
  if (before.quiet.on !== after.quiet.on)
    return after.quiet.on ? `Quiet hours on: ${after.quiet.start} to ${after.quiet.end}` : "Quiet hours off";
  return "Saved";
}
