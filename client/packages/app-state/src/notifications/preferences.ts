/** Settings → Notifications: kinds, private titles and quiet hours, and the words the apps show for them. */
import type { NotificationSettings } from "@cadenza/app-transport/api";

/** The switches for kinds of notification, in the order Settings shows them. */
export const KIND_SWITCHES = [
  { key: "question", label: "When an agent asks a question" },
  { key: "review", label: "When an agent wants your OK", note: "Also when an agent posts work for you to look at." },
  {
    key: "request",
    label: "When an agent wants to read or publish something of yours",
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

/** The line under the Private titles switch. */
export function privateTitlesLine(s: NotificationSettings): string {
  return s.private_titles
    ? "Lock screens show “An agent asks a question”, never what it wrote."
    : "Titles show on the lock screen: the agent's short title, never its work.";
}

/** Turns quiet hours on or off; turning them on uses this device's time zone, so they follow the owner. */
export function withQuietHours(s: NotificationSettings, on: boolean, timeZone: string): NotificationSettings {
  return { ...s, quiet: { ...s.quiet, on, tz: on && timeZone ? timeZone : s.quiet.tz } };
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
