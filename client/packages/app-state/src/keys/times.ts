/** Times as the screens about keys say them, on this device's clock. All in seconds. */
import { MONTHS } from "../format.ts";
import type { CardView } from "./card.ts";
import type { Duration } from "./parts.ts";

const two = (n: number) => String(n).padStart(2, "0");
const dayOf = (at: Date) => new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime();

/** "14:32", "yesterday 14:32", "tomorrow 14:32", "26 Dec 14:32". */
export function timeText(seconds: number, now: number): string {
  const at = new Date(seconds * 1000);
  const today = new Date(now * 1000);
  const clock = `${two(at.getHours())}:${two(at.getMinutes())}`;
  // Rounded, for a day may have 23 or 25 hours.
  const days = Math.round((dayOf(at) - dayOf(today)) / 86_400_000);
  if (days === 0) return clock;
  if (days === -1) return `yesterday ${clock}`;
  if (days === 1) return `tomorrow ${clock}`;
  const year = at.getFullYear() === today.getFullYear() ? "" : ` ${at.getFullYear()}`;
  return `${at.getDate()} ${MONTHS[at.getMonth()]}${year} ${clock}`;
}

/** As on the server, count from the earlier of the two request times. */
export function choiceEnd(asked: number, { pick, known }: CardView, now: number): string {
  return pick ? endText(Math.min(asked, known?.row.asked ?? asked) + pick, now) : "";
}

/** The local end printed on the button, countdown and receipt. AM and PM stay on the line of their time. */
export function endText(seconds: number, now: number): string {
  const at = new Date(seconds * 1000);
  const today = new Date(now * 1000);
  const clock = at.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" }).replaceAll(" ", "\u00a0");
  const days = Math.round((dayOf(at) - dayOf(today)) / 86_400_000);
  if (!days) return clock;
  const day = at.toLocaleDateString(
    undefined,
    Math.abs(days) < 7
      ? { weekday: "short" }
      : { month: "short", day: "numeric", year: at.getFullYear() === today.getFullYear() ? undefined : "numeric" },
  );
  return `${day} ${clock}`;
}

export const counted = (n: number, word: string): string => `${n} ${word}${n === 1 ? "" : "s"}`;

/** "12 minutes left". Never none while there is any. */
export function leftText(seconds: number, short = false): string {
  if (seconds <= 0) return "Ending";
  const minutes = Math.ceil(seconds / 60);
  if (minutes >= 1440) return "1 day left";
  const hours = Math.floor(minutes / 60);
  if (hours) return short ? `${hours} h left` : `${counted(hours, "hour")} left`;
  return short ? `${minutes} min left` : `${counted(minutes, "minute")} left`;
}

export const FULL: Record<Duration, string> = { 0: "once", 900: "15 minutes", 3600: "1 hour", 86400: "1 day" };

/** How much of its time a permission had before it was stopped: "4 of 15 minutes". */
export function spentText(seconds: number, duration: Duration): string {
  const whole = duration / 60;
  const minutes = Math.min(whole, Math.max(0, Math.floor(seconds / 60)));
  if (duration !== 86400) return `${minutes} of ${whole} minutes`;
  return minutes < 60 ? `${counted(minutes, "minute")} of 1 day` : `${Math.floor(minutes / 60)} of 24 hours`;
}
