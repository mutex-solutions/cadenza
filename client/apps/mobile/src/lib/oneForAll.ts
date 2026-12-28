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
 * The one set of quiet hours for sources that had their own: on when any has them on, from the first start to the last
 * end, so nothing rings that was quiet before. Sources in several time zones are counted in the phone's.
 */
export function oneQuiet(all: readonly [Quiet, ...Quiet[]], phoneZone: string, now = new Date()): Quiet {
  const on = all.filter((q) => q.on);
  const [first] = on;
  if (!first) return all[0];
  const tz = on.every((q) => q.tz === first.tz) ? first.tz : phoneZone;
  const spans = on.map((q) => {
    const start = turn(minutes(q.start) + (q.tz === tz ? 0 : minutesIn(tz, now) - minutesIn(q.tz, now)));
    return { start, long: turn(minutes(q.end) - minutes(q.start)) };
  });
  // The shortest stretch that holds them all; it begins where one of them does.
  const best = spans
    .map(({ start }) => ({ start, long: Math.max(...spans.map((s) => turn(s.start - start) + s.long)) }))
    .reduce((a, b) => (b.long < a.long ? b : a));
  return { on: true, start: clock(best.start), end: clock(turn(best.start + Math.min(best.long, DAY - 1))), tz };
}

export const sameQuiet = (a: Quiet, b: Quiet): boolean =>
  a.on === b.on && (!a.on || (a.start === b.start && a.end === b.end && a.tz === b.tz));

const RANK: Shows[] = ["nothing", "who", "everything"];

/**
 * What the page shows for kinds and Preview where sources differ: a kind is on when any source sends it, and Preview is
 * the most any of them shows. It only says so: each keeps its own until the person chooses.
 */
export function shownFor(all: readonly [NotificationSettings, ...NotificationSettings[]]): Omit<NotificationSettings, "quiet"> {
  const any = (k: "question" | "review" | "request" | "publish") => all.some((s) => s[k]);
  const most = all.reduce((a, b) => (RANK.indexOf(showsNow(b)) > RANK.indexOf(showsNow(a)) ? b : a));
  return {
    question: any("question"),
    review: any("review"),
    request: any("request"),
    publish: any("publish"),
    // A server that knows Who and where decides which choices there are.
    shows: all.some((s) => s.shows !== undefined) ? showsNow(most) : undefined,
    private_titles: most.private_titles,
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
