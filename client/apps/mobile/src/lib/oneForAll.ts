/** Notifications are set once for every source, though each server keeps its own copy: what one page says of several. */
import { showsNow, titleCarriers, type PhoneOS, type Shows } from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";

type Quiet = NotificationSettings["quiet"];

const DAY = 24 * 60;
const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));
const clock = (m: number) => [Math.floor(m / 60), m % 60].map((n) => String(n).padStart(2, "0")).join(":");
const turn = (m: number) => ((m % DAY) + DAY) % DAY;

/** The minutes of the day it is in a time zone. Throws for a zone this phone doesn't know. */
function minutesIn(tz: string, at: Date): number {
  return minutes(new Intl.DateTimeFormat("en-GB", { timeZone: tz, hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(at));
}

/**
 * The quiet hours of several sources as one page can compare them: as each server says them, or in the phone's time
 * zone where those that are on count in several.
 */
export function inOneZone(all: readonly Quiet[], phoneZone: string, now = new Date()): Quiet[] {
  const zones = new Set(all.filter((q) => q.on).map((q) => q.tz));
  if (zones.size < 2) return [...all];
  return all.map((q) => {
    if (!q.on || q.tz === phoneZone) return q;
    try {
      const by = minutesIn(phoneZone, now) - minutesIn(q.tz, now);
      return { ...q, start: clock(turn(minutes(q.start) + by)), end: clock(turn(minutes(q.end) + by)), tz: phoneZone };
    } catch {
      return q;
    }
  });
}

const sameQuiet = (a: Quiet, b: Quiet): boolean => a.on === b.on && (!a.on || (a.start === b.start && a.end === b.end && a.tz === b.tz));

const KINDS = ["question", "review", "request", "publish"] as const;
export type OneSetting = (typeof KINDS)[number] | "shows" | "quiet";

/** The settings that are not the same at all these sources. */
export function varying([first, ...rest]: readonly NotificationSettings[]): ReadonlySet<OneSetting> {
  const out = new Set<OneSetting>();
  if (!first) return out;
  for (const s of rest) {
    for (const k of KINDS) if (s[k] !== first[k]) out.add(k);
    if (showsNow(s) !== showsNow(first)) out.add("shows");
    if (!sameQuiet(s.quiet, first.quiet)) out.add("quiet");
  }
  return out;
}

const RANK: Shows[] = ["nothing", "who", "everything"];

/**
 * What the page shows where sources differ: a kind is on when any source sends it, Preview is the most any of them shows,
 * and quiet hours are the first that are on. It only says so: each keeps its own until the person chooses.
 */
export function shownFor(all: readonly [NotificationSettings, ...NotificationSettings[]]): NotificationSettings {
  const any = (k: (typeof KINDS)[number]) => all.some((s) => s[k]);
  const most = all.reduce((a, b) => (RANK.indexOf(showsNow(b)) > RANK.indexOf(showsNow(a)) ? b : a));
  return {
    question: any("question"),
    review: any("review"),
    request: any("request"),
    publish: any("publish"),
    // A server that knows Who and where decides which choices there are.
    shows: all.some((s) => s.shows !== undefined) ? showsNow(most) : undefined,
    private_titles: most.private_titles,
    quiet: (all.find((s) => s.quiet.on) ?? all[0]).quiet,
  };
}

/** A time as typed, "2215" and "7:00" too, as the servers write it; anything else as it is. */
export function typedTime(text: string): string {
  const m = /^(\d{1,2}):(\d{2})$/.exec(text.trim()) ?? /^(\d{2})(\d{2})$/.exec(text.trim());
  return m?.[1] && m[2] ? `${m[1].padStart(2, "0")}:${m[2]}` : text.trim();
}

/** A time half an hour earlier or later. */
export const stepped = (time: string, by: number): string => clock(turn(minutes(time) + by));

/** Who carries what notifications show to this phone, from all sources, in the words of a sentence; "" when nobody does. */
export function carriers(pushes: readonly (PushConfig | null | undefined)[], os: PhoneOS): string {
  const store = os === "ios" ? "Apple" : "Google";
  const all = pushes.flatMap((p) => titleCarriers(p).split(" and ")).filter(Boolean);
  const names = [...new Set(all.map((c) => (/Apple|Google/.test(c) ? store : c)))].sort(
    (a, b) => Number(a === store) - Number(b === store),
  );
  return names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}` : (names[0] ?? "");
}
